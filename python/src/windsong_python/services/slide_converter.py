import asyncio
import os
import re
import signal
import subprocess
from contextlib import suppress
from pathlib import Path
from tempfile import TemporaryDirectory
from time import monotonic
from typing import BinaryIO

import structlog
from starlette.concurrency import run_in_threadpool

logger = structlog.get_logger()

MAX_UPLOAD_BYTES = 100 * 1024 * 1024
COPY_CHUNK_BYTES = 1024 * 1024


class SlideConversionError(Exception):
    pass


class SlideConversionTimeout(SlideConversionError):
    pass


class SlideUploadTooLarge(SlideConversionError):
    pass


class SlideConverter:
    def __init__(self) -> None:
        self._semaphore = asyncio.Semaphore(1)

    async def convert(self, source: BinaryIO, suffix: str) -> tuple[bytes, int]:
        async with self._semaphore:
            started_at = monotonic()
            logger.info("slide conversion started", extension=suffix)
            try:
                pdf, page_count = await run_in_threadpool(_convert, source, suffix)
            except (OSError, SlideConversionError) as exc:
                logger.error(
                    "slide conversion failed",
                    extension=suffix,
                    duration_ms=round((monotonic() - started_at) * 1000),
                    error=str(exc),
                )
                if isinstance(exc, OSError):
                    raise SlideConversionError("could not convert slide") from exc
                raise

            logger.info(
                "slide conversion completed",
                extension=suffix,
                duration_ms=round((monotonic() - started_at) * 1000),
                page_count=page_count,
            )
            return pdf, page_count


def _convert(source: BinaryIO, suffix: str) -> tuple[bytes, int]:
    with TemporaryDirectory(prefix="windsong-slide-") as temp_dir:
        workspace = Path(temp_dir).resolve()
        input_path = workspace / f"source{suffix}"
        pdf_path = workspace / "source.pdf"
        env = {**os.environ, "HOME": str(workspace), "TMPDIR": str(workspace), "LC_ALL": "C.UTF-8"}

        with input_path.open("wb") as destination:
            size = 0
            while chunk := source.read(COPY_CHUNK_BYTES):
                size += len(chunk)
                if size > MAX_UPLOAD_BYTES:
                    raise SlideUploadTooLarge("slide file too large")
                destination.write(chunk)

        _run_command(
            [
                "soffice",
                "--headless",
                "--norestore",
                "--nolockcheck",
                "--nodefault",
                f"-env:UserInstallation={(workspace / 'profile').as_uri()}",
                "--convert-to",
                "pdf",
                "--outdir",
                str(workspace),
                str(input_path),
            ],
            timeout=120,
            env=env,
        )
        if not pdf_path.is_file():
            raise SlideConversionError("libreoffice did not produce a pdf")

        info = _run_command(["pdfinfo", str(pdf_path)], timeout=10, env=env)
        pages = re.search(r"^Pages:[ \t]+([1-9][0-9]*)[ \t]*$", info, re.MULTILINE)
        if pages is None:
            raise SlideConversionError("pdfinfo did not report a valid page count")
        return pdf_path.read_bytes(), int(pages.group(1))


def _run_command(args: list[str], *, timeout: int, env: dict[str, str]) -> str:
    with subprocess.Popen(
        args,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        encoding="utf-8",
        errors="replace",
        start_new_session=True,
    ) as process:
        try:
            stdout, stderr = process.communicate(timeout=timeout)
        except subprocess.TimeoutExpired as exc:
            # LibreOffice can launch a child process that outlives its wrapper.
            with suppress(ProcessLookupError):
                os.killpg(process.pid, signal.SIGKILL)
            process.communicate()
            raise SlideConversionTimeout(f"{args[0]} timed out") from exc

        if process.returncode:
            raise SlideConversionError(
                f"{args[0]} exited with status {process.returncode}: {stderr.strip()[-1000:]}"
            )
        return stdout
