import signal
import subprocess
from collections.abc import AsyncIterator
from pathlib import Path
from unittest.mock import MagicMock, patch

import httpx
import pytest
import pytest_asyncio

from windsong_python.main import app

pytestmark = pytest.mark.asyncio
PDF = b"%PDF-1.7\n"
DECK = b"presentation content"


@pytest_asyncio.fixture
async def client() -> AsyncIterator[httpx.AsyncClient]:
    async with httpx.AsyncClient(
        transport=httpx.ASGITransport(app=app), base_url="http://test"
    ) as http_client:
        yield http_client


def _process(*, stdout: str = "", stderr: str = "", exit_code: int = 0) -> MagicMock:
    process = MagicMock()
    process.__enter__.return_value = process
    process.communicate.return_value = (stdout, stderr)
    process.returncode = exit_code
    return process


@pytest.mark.parametrize("filename", ["deck.pptx", "deck.PPT"])
async def test_convert_returns_pdf_and_page_count(client: httpx.AsyncClient, filename: str) -> None:
    workspaces = []

    def start_process(args: list[str], **kwargs) -> MagicMock:
        workspace = Path(kwargs["env"]["HOME"])
        if args[0] == "soffice":
            workspaces.append(workspace)
            assert kwargs["env"]["TMPDIR"] == str(workspace)
            assert kwargs["start_new_session"]
            assert f"-env:UserInstallation={(workspace / 'profile').as_uri()}" in args
            assert Path(args[-1]).suffix == Path(filename).suffix.lower()
            assert Path(args[-1]).read_bytes() == DECK
            (workspace / "source.pdf").write_bytes(PDF)
            return _process()

        assert args == ["pdfinfo", str(workspace / "source.pdf")]
        return _process(stdout="Title:          Title\nPages:          24\n")

    with patch("subprocess.Popen", side_effect=start_process) as popen:
        response = await client.post("/api/slides/convert", files={"file": (filename, DECK)})

    assert response.status_code == 200
    assert response.headers["Content-Type"] == "application/pdf"
    assert response.headers["X-Slide-Page-Count"] == "24"
    assert response.content == PDF
    assert popen.call_count == 2
    assert not workspaces[0].exists()


async def test_convert_rejects_unsupported_extension(client: httpx.AsyncClient) -> None:
    with patch("subprocess.Popen") as popen:
        response = await client.post("/api/slides/convert", files={"file": ("deck.pdf", PDF)})

    assert response.status_code == 400
    popen.assert_not_called()


async def test_convert_rejects_oversized_upload(client: httpx.AsyncClient) -> None:
    with (
        patch("windsong_python.api.slides.MAX_UPLOAD_BYTES", 3),
        patch("subprocess.Popen") as popen,
    ):
        response = await client.post("/api/slides/convert", files={"file": ("deck.pptx", DECK)})

    assert response.status_code == 413
    popen.assert_not_called()


@pytest.mark.parametrize("exit_code", [0, 1])
async def test_convert_returns_500_when_libreoffice_does_not_produce_pdf(
    client: httpx.AsyncClient, exit_code: int
) -> None:
    failed_process = _process(exit_code=exit_code, stderr="could not open source document")
    with patch("subprocess.Popen", return_value=failed_process) as popen:
        response = await client.post("/api/slides/convert", files={"file": ("deck.pptx", DECK)})

    assert response.status_code == 500
    assert response.json() == {"detail": "Slide conversion failed"}
    assert popen.call_count == 1
    assert not Path(popen.call_args.kwargs["env"]["HOME"]).exists()


async def test_convert_returns_504_and_kills_process_group_on_timeout(
    client: httpx.AsyncClient,
) -> None:
    process = _process()
    process.pid = 12345
    process.communicate.side_effect = [subprocess.TimeoutExpired("soffice", 120), ("", "")]

    with patch("subprocess.Popen", return_value=process) as popen, patch("os.killpg") as killpg:
        response = await client.post("/api/slides/convert", files={"file": ("deck.pptx", DECK)})

    assert response.status_code == 504
    assert response.json() == {"detail": "Slide conversion timed out"}
    killpg.assert_called_once_with(process.pid, signal.SIGKILL)
    assert process.communicate.call_count == 2
    assert process.communicate.call_args_list[0].kwargs == {"timeout": 120}
    assert not Path(popen.call_args.kwargs["env"]["HOME"]).exists()
