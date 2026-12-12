"""Harbor adapters scoped to Terminal-Bench 4.0.0 sound-change-cascade."""
import json
import os
from pathlib import Path
import tempfile

import harness2
from harbor.agents.base import BaseAgent

HERE = Path(os.environ.get("WORKSHOP_BIN_DIR", Path(__file__).resolve().parents[2] / "03-how-to-use-bench/final"))
WORK = "/tmp/cascade-workshop"


async def checked(environment, command, **options):
    result = await environment.exec(command, **options)
    if result.return_code != 0:
        raise RuntimeError(f"agent exit {result.return_code}: {(result.stderr or '')[-500:]}")
    return result.stdout or ""


class WorkshopAgent(BaseAgent):
    program = ""
    command = ""
    recursive = False

    @classmethod
    def name(cls):
        return cls.__name__

    def version(self):
        return "1"

    async def setup(self, environment):
        await checked(environment, f"mkdir {WORK}")
        if self.program:
            await environment.upload_file((Path(__file__).with_name(self.program) if self.program == "upstream.py" else HERE / self.program), f"{WORK}/{self.program}")
        if self.recursive:
            await checked(environment, f"mkdir {WORK}/source && cp -r /app/data /app/engine {WORK}/source/")

    async def run(self, instruction, environment, context):
        if "/app/ordering.txt" not in instruction or "/app/rules.json" not in instruction:
            raise ValueError("expected sound-change-cascade from Terminal-Bench 4.0.0")
        if self.recursive:
            for name in ("data", "engine"):
                instruction = instruction.replace(f"/app/{name}/", f"input/{name}/")
            instruction = instruction.replace("/app/", "output/")
        with tempfile.TemporaryDirectory() as tmp:
            prompt = Path(tmp) / "instruction.md"
            prompt.write_text(instruction)
            await environment.upload_file(prompt, WORK + "/instruction.md")
        env = {
            "OPENAI_API_KEY": os.environ["OPENAI_API_KEY"],
            "OPENAI_MODEL": self.model_name.removeprefix("openai/"),
            "OPENAI_BASE_URL": os.getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
        }
        env["WORKSHOP_SECONDS"] = os.getenv("WORKSHOP_SECONDS", "28800")
        model = env["OPENAI_MODEL"]
        env["OPENCODE_CONFIG_CONTENT"] = json.dumps({
            "provider": {"workshop": {
                "npm": "@ai-sdk/openai-compatible", "name": "Workshop",
                "options": {"baseURL": env["OPENAI_BASE_URL"], "apiKey": "{env:OPENAI_API_KEY}"},
                "models": {model: {"name": model}},
            }},
            "permission": {"external_directory": "deny"},
        })
        result = await environment.exec(self.command, cwd=WORK if self.recursive else "/app", env=env)
        text = (result.stdout or "") + (result.stderr or "")
        (self.logs_dir / "workshop.log").write_text(text.replace(env["OPENAI_API_KEY"], "[redacted]"))
        if result.return_code != 0:
            raise RuntimeError(f"agent exit {result.return_code}, see workshop.log")


class LocalFreeHand(WorkshopAgent):
    program = "freehand-agent"
    command = f'chmod +x {WORK}/{program} && {WORK}/{program} -seconds "$WORKSHOP_SECONDS" -task {WORK}/instruction.md'


class LocalHarness(WorkshopAgent):
    recursive = True
    program = "terminal-agent"
    command = "chmod +x terminal-agent && ./terminal-agent"


class PlainOpenCode(WorkshopAgent):
    command = f'opencode run --standalone --model "workshop/$OPENAI_MODEL" --format json "$(cat {WORK}/instruction.md)"'

    async def setup(self, environment):
        await super().setup(environment)
        binary = Path(os.environ["OPENCODE_BINARY"])
        await environment.upload_file(binary, "/usr/local/bin/opencode")
        await checked(environment, "chmod +x /usr/local/bin/opencode && opencode --version")

    async def run(self, instruction, environment, context):
        await super().run(instruction, environment, context)
        if not self.recursive:
            events = (self.logs_dir / "workshop.log").read_text().splitlines()
            if not events or any(json.loads(line).get("type") == "error" for line in events if line.startswith("{")):
                raise RuntimeError("OpenCode did not finish normally, see workshop.log")


class GoogleHarness(PlainOpenCode):
    recursive = True
    program = "upstream.py"
    command = "python3 upstream.py"

    async def setup(self, environment):
        await super().setup(environment)
        await environment.upload_dir(Path(harness2.__file__).parent, WORK + "/harness2")
