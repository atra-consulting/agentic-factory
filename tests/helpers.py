import copy
import json
import shutil
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FIXTURES = ROOT / "tests" / "fixtures"
DOD_DEFAULTS = ROOT / "factory" / "defaults" / "dod"


def slice_config() -> dict:
    return copy.deepcopy(json.loads((FIXTURES / "github-slice.json").read_text()))


def design_example() -> dict:
    return json.loads((FIXTURES / "design-example.json").read_text())


class TempRepo:
    """A temp folder with .factory/config.json, DoD files and assessment."""

    def __init__(self, cfg: dict | None = None, dod: bool = True, assessment: bool = True,
                 raw: str | None = None):
        self.dir = tempfile.TemporaryDirectory()
        self.path = Path(self.dir.name)
        fac = self.path / ".factory"
        fac.mkdir()
        if raw is not None:
            (fac / "config.json").write_text(raw, encoding="utf-8")
        elif cfg is not None:
            (fac / "config.json").write_text(json.dumps(cfg, indent=2), encoding="utf-8")
        if dod:
            shutil.copytree(DOD_DEFAULTS, fac / "dod")
        if assessment:
            (fac / "assessment.md").write_text("# Assessment\n", encoding="utf-8")

    def __enter__(self) -> Path:
        return self.path

    def __exit__(self, *exc) -> None:
        self.dir.cleanup()
