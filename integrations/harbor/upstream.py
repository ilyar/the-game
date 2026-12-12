"""Terminal-Bench 4 sound-change-cascade adapter for google-research/harness2."""
import json
import os
from pathlib import Path
import shutil
import subprocess

from harness2.benchmarks.jobbench import render_opencode_tree
from harness2.core import tree
from harness2.core.proposer import Proposer, _opencode_stdout, _opencode_cost
from harness2.core.schedule import run_task
from harness2.core.spec import BenchPrompts, BenchSpec, ChannelSpec
from harness2.substrate.opencode import OpencodeSubstrate

TASK = "sound-change-cascade"
FILES = ("rules.json", "ordering.txt")


def opencode(cwd, model, prompt, timeout):
    result = subprocess.run(
        ["opencode", "run", "--standalone", "--model", model, "--format", "json", prompt],
        cwd=cwd, text=True, capture_output=True, timeout=timeout,
        env={**os.environ, "XDG_DATA_HOME": str(cwd / ".data"),
             "XDG_STATE_HOME": str(cwd / ".state")},
    )
    if result.returncode:
        raise RuntimeError(f"OpenCode exited {result.returncode}: {result.stderr[-500:]}")
    if not result.stdout.strip() or _opencode_stdout(result.stdout)[1]:
        raise RuntimeError("OpenCode returned an empty stream or an error event")
    return result.stdout


class InstalledProposer(Proposer):
    """Use the installed CLI instead of a Bun checkout of the same CLI."""

    def _opencode(self, cwd, mission, system, wall):
        (cwd / "MISSION.md").write_text(system + "\n" + mission)
        (cwd / "opencode.json").write_text(json.dumps({"agent": {"build": {"steps": self.spec.steps}}}))
        events = opencode(cwd, self.spec.model, "Read MISSION.md and complete that mission.", wall)
        text, error = _opencode_stdout(events)
        return text, _opencode_cost(events), error


class Cascade:
    def __init__(self, root, model):
        self.root = root
        self.model = model
        self.substrate = OpencodeSubstrate()
        channel = ChannelSpec("opencode", model, effort="")
        self.spec = BenchSpec(
            name="cascade", runs_root=root / "runs", install_mode="workspace_config",
            prompts=BenchPrompts(work="infer ordered sound changes from examples"),
            channels={"proposer": channel, "selector": channel},
        )
        surface = self.substrate.surface()
        base = dict.fromkeys(surface.always_on, "")
        base["systemprompt.md"] = "Complete the task and write the requested files to output/."
        tree.write_tree(surface, base, self.base_harness(), stubs=True)

    def tasks(self, split="all"):
        return [TASK]

    def domain_of(self, task_id):
        return "linguistics"

    def task_prompt(self, task_id):
        return (self.root / "instruction.md").read_text()

    def task_files(self, task_id):
        return self.root / "source"

    def base_harness(self):
        return self.root / "base"

    def validate_tree(self, harness):
        if not harness.get("systemprompt.md", "").strip():
            raise ValueError("missing system prompt")

    def execute(self, task_id, harness_dir, run_id, *, timeout=None):
        work = self.root / "executions" / run_id
        work.parent.mkdir(parents=True, exist_ok=True)
        render_opencode_tree(harness_dir or self.base_harness(), work, {})
        shutil.copytree(self.task_files(task_id), work / "input")
        (work / "output").mkdir()
        events = opencode(work, self.model, self.task_prompt(task_id), timeout or 28800)
        (work / "events.jsonl").write_text(events)
        return work

    def trajectory(self, run_dir, *, obs_trunc):
        return (run_dir / "events.jsonl").read_text()[-obs_trunc:]

    def deliverable_files(self, run_dir):
        return {name: (run_dir / "output" / name).read_text(errors="replace")
                for name in FILES if (run_dir / "output" / name).is_file()}

    def delivered(self, run_dir):
        return bool(self.deliverable_files(run_dir))

    def deliverable_text(self, run_dir):
        return json.dumps(self.deliverable_files(run_dir))


def run(root, model, destination):
    adapter = Cascade(root, model)
    proposer = InstalledProposer(adapter.spec.channels["proposer"], audit_dir=root / "audit")
    result = run_task(TASK, 1, adapter=adapter, prop=proposer, modes=("agg",),
                      runs_root=adapter.spec.runs_root)
    chosen = result.selections.get("agg", {}).get("chosen_run_dir")
    if result.errors:
        print(result.errors)
        if any("no candidate produced an artifact" not in err for err in result.errors):
            raise RuntimeError("Harness² reported an execution error")
    if chosen:
        for name in FILES:
            source = Path(chosen) / "output" / name
            if source.is_file():
                shutil.copyfile(source, destination / name)
    elif not result.errors or len(list((root / "executions").rglob("events.jsonl"))) < 4:
        raise RuntimeError("Harness² did not complete its four executions")


if __name__ == "__main__":
    run(Path.cwd(), "workshop/" + os.environ["OPENAI_MODEL"], Path("/app"))
