from pathlib import Path
from typing import Annotated

from fastapi import APIRouter, File, HTTPException, Response, UploadFile

from windsong_python.services.slide_converter import (
    MAX_UPLOAD_BYTES,
    SlideConversionError,
    SlideConversionTimeout,
    SlideConverter,
    SlideUploadTooLarge,
)

router = APIRouter()
slide_converter = SlideConverter()


@router.post(
    "/slides/convert",
    response_class=Response,
    responses={
        200: {
            "content": {"application/pdf": {"schema": {"type": "string", "format": "binary"}}},
            "headers": {"X-Slide-Page-Count": {"schema": {"type": "integer"}}},
        },
    },
)
async def convert_slide(file: Annotated[UploadFile, File()]) -> Response:
    suffix = Path(file.filename or "").suffix.lower()
    if suffix not in {".pptx", ".ppt"}:
        raise HTTPException(status_code=400, detail="Only .pptx and .ppt files are supported")
    if file.size is not None and file.size > MAX_UPLOAD_BYTES:
        raise HTTPException(status_code=413, detail="Slide file exceeds the 100 MiB limit")

    try:
        pdf, page_count = await slide_converter.convert(file.file, suffix)
    except SlideUploadTooLarge as exc:
        raise HTTPException(status_code=413, detail="Slide file exceeds the 100 MiB limit") from exc
    except SlideConversionTimeout as exc:
        raise HTTPException(status_code=504, detail="Slide conversion timed out") from exc
    except SlideConversionError as exc:
        raise HTTPException(status_code=500, detail="Slide conversion failed") from exc

    return Response(
        content=pdf,
        media_type="application/pdf",
        headers={"X-Slide-Page-Count": str(page_count)},
    )
