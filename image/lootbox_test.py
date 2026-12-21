import importlib.util
import json
import os
import stat
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("lootbox", HERE / "lootbox.py")
lootbox = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lootbox)


class LootboxStateTests(unittest.TestCase):
    def test_targets_domains_credentials_and_notes(self):
        state = lootbox.default_state()
        t1 = lootbox.add_target(state, "10.10.10.10", note="initial")
        t2 = lootbox.add_target(state, "10.10.10.25", note="pivot")
        self.assertEqual(len(state["targets"]), 2)
        self.assertEqual(state["active_target"], t1["id"])
        self.assertEqual(t2["note"], "pivot")
        lootbox.use_entry(state, "target", t2["id"])
        self.assertEqual(state["active_target"], t2["id"])
        lootbox.set_note(state, "target", t2["id"], "domain controller")
        self.assertEqual(lootbox.active_entry(state, "target")["note"], "domain controller")
        lootbox.unset_active(state, "target")
        self.assertIsNone(lootbox.active_entry(state, "target"))
        lootbox.use_entry(state, "target", t1["id"])
        lootbox.delete_entry(state, "target", t1["id"])
        self.assertIsNone(state["active_target"])

        d1 = lootbox.add_domain(state, "corp.local", note="main AD")
        self.assertEqual(lootbox.active_entry(state, "domain")["value"], "corp.local")
        lootbox.add_domain(state, "dev.corp.local", note="secondary")
        self.assertEqual(lootbox.active_entry(state, "domain")["id"], d1["id"])

        c1 = lootbox.add_credential(state, "alice", "Password123!", note="found in share")
        c2 = lootbox.add_credential(state, "guest", "", note="anonymous")
        self.assertEqual(state["active_credential"], c1["id"])
        self.assertEqual(c2["password"], "")
        lootbox.use_entry(state, "cred", c2["id"])
        self.assertEqual(lootbox.active_entry(state, "cred")["username"], "guest")

    def test_duplicates_and_validation(self):
        state = lootbox.default_state()
        lootbox.add_target(state, "10.10.10.10")
        with self.assertRaises(lootbox.LootboxError):
            lootbox.add_target(state, "10.10.10.10")
        with self.assertRaises(lootbox.LootboxError):
            lootbox.add_target(state, "  ")
        lootbox.add_credential(state, "alice", "pw")
        with self.assertRaises(lootbox.LootboxError):
            lootbox.add_credential(state, "alice", "pw")
        # Different password for the same username is allowed.
        lootbox.add_credential(state, "alice", "other")
        with self.assertRaises(lootbox.LootboxError):
            lootbox.use_entry(state, "target", 99)
        with self.assertRaises(lootbox.LootboxError):
            lootbox.delete_entry(state, "target", 99)
        with self.assertRaises(lootbox.LootboxError):
            lootbox.set_lport(state, "0")
        with self.assertRaises(lootbox.LootboxError):
            lootbox.set_lport(state, "65536")
        with self.assertRaises(lootbox.LootboxError):
            lootbox.set_lport(state, "abc")
        with self.assertRaises(lootbox.LootboxError):
            lootbox.set_lhost(state, "")

    def test_env_script_uses_namespaced_variables(self):
        state = lootbox.default_state()
        lootbox.add_target(state, "10.10.10.10")
        lootbox.add_domain(state, "corp.local")
        lootbox.add_credential(state, "alice", "p@ss'word $1")
        lootbox.set_lhost(state, "10.10.14.20")
        lootbox.set_lport(state, "4444")
        script = lootbox.shell_env_script(state)

        bash_script = (
            "USER=root\n"
            + script
            + "\nprintf '%s|%s|%s|%s|%s|%s|%s\\n' "
            '"$LB_TARGET" "$LB_DOMAIN" "$LB_USER" "$LB_PASS" "$LHOST" "$LPORT" "$USER"\n'
        )
        result = subprocess.run(
            ["bash", "-c", bash_script], capture_output=True, text=True, check=True
        )
        self.assertEqual(
            result.stdout.strip(),
            "10.10.10.10|corp.local|alice|p@ss'word $1|10.10.14.20|4444|root",
        )

        # Clearing the active credential unsets LB_USER/LB_PASS and leaves
        # standard POSIX shell variables alone.
        lootbox.unset_active(state, "cred")
        bash_script = (
            "USER=root\n"
            + lootbox.shell_env_script(state)
            + "\nprintf '%s|%s|%s|%s|%s\\n' "
            '\"${LB_USER-unset}\" \"${LB_PASS-unset}\" \"$USER\" \"${USERNAME-unset}\" \"${PASSWORD-unset}\"\n'
        )
        result = subprocess.run(
            ["bash", "-c", bash_script], capture_output=True, text=True, check=True
        )
        self.assertEqual(result.stdout.strip(), "unset|unset|root|unset|unset")

    def test_state_file_permissions_and_roundtrip(self):
        with tempfile.TemporaryDirectory() as tmp:
            state_path = os.path.join(tmp, "nested", "lootbox.json")
            env_path = os.path.join(tmp, "nested", "env.sh")
            old_state = os.environ.get("LOOTBOX_STATE")
            old_env = os.environ.get("LOOTBOX_ENV_FILE")
            os.environ["LOOTBOX_STATE"] = state_path
            os.environ.pop("LOOTBOX_ENV_FILE", None)
            try:
                state = lootbox.default_state()
                lootbox.add_target(state, "10.10.10.10", note="test")
                lootbox.save_state(state, state_path)
                loaded = lootbox.load_state(state_path)
                self.assertEqual(loaded["targets"][0]["value"], "10.10.10.10")
                self.assertEqual(loaded["targets"][0]["note"], "test")
                self.assertEqual(stat.S_IMODE(os.stat(state_path).st_mode), 0o600)
                self.assertEqual(stat.S_IMODE(os.stat(env_path).st_mode), 0o600)
                self.assertEqual(stat.S_IMODE(os.stat(os.path.dirname(state_path)).st_mode), 0o700)
                with open(state_path, encoding="utf-8") as fh:
                    data = json.load(fh)
                self.assertEqual(data["active_target"], 1)
            finally:
                if old_state is None:
                    os.environ.pop("LOOTBOX_STATE", None)
                else:
                    os.environ["LOOTBOX_STATE"] = old_state
                if old_env is not None:
                    os.environ["LOOTBOX_ENV_FILE"] = old_env


class LootboxCLITests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.state = os.path.join(self.tmp.name, "lootbox.json")
        self.env_file = os.path.join(self.tmp.name, "env.sh")
        self.env = dict(os.environ)
        self.env["LOOTBOX_STATE"] = self.state
        self.env["LOOTBOX_ENV_FILE"] = self.env_file

    def tearDown(self):
        self.tmp.cleanup()

    def run_cli(self, *args, check=True, input_text=None):
        result = subprocess.run(
            [sys.executable, str(HERE / "lootbox.py"), *args],
            env=self.env,
            input=input_text,
            capture_output=True,
            text=True,
        )
        if check and result.returncode != 0:
            self.fail(f"lootbox {' '.join(args)} failed: {result.stderr}")
        return result

    def env_value(self, name):
        result = subprocess.run(
            ["bash", "-c", f'source "$LOOTBOX_ENV_FILE"; printf "%s" "${{{name}-}}"'],
            env=self.env,
            capture_output=True,
            text=True,
            check=True,
        )
        return result.stdout

    def test_full_cli_workflow(self):
        out = self.run_cli("target", "add", "10.10.10.10", "--note", "initial host")
        self.assertIn("(active)", out.stdout)
        self.run_cli("target", "add", "10.10.10.25", "--note", "pivot target")
        listing = self.run_cli("target", "list").stdout
        self.assertIn("* #1", listing)
        self.assertIn("10.10.10.25", listing)
        self.assertEqual(self.env_value("LB_TARGET"), "10.10.10.10")

        self.run_cli("target", "use", "2")
        self.assertEqual(self.env_value("LB_TARGET"), "10.10.10.25")
        self.run_cli("target", "note", "2", "domain", "controller")
        self.assertEqual(json.loads(Path(self.state).read_text())["targets"][1]["note"], "domain controller")
        self.run_cli("target", "note", "2")
        self.assertEqual(json.loads(Path(self.state).read_text())["targets"][1]["note"], "")

        self.run_cli("domain", "add", "corp.local")
        self.assertEqual(self.env_value("LB_DOMAIN"), "corp.local")
        self.run_cli("cred", "add", "alice", "--password", "s3cret!", "--note", "share")
        self.assertEqual(self.env_value("LB_USER"), "alice")
        self.assertEqual(self.env_value("LB_PASS"), "s3cret!")
        self.run_cli("cred", "add", "guest", "--password", "")
        self.run_cli("cred", "use", "2")
        self.assertEqual(self.env_value("LB_USER"), "guest")
        self.assertEqual(self.env_value("LB_PASS"), "")
        self.run_cli("cred", "unset")
        self.assertNotIn("export LB_PASS", Path(self.env_file).read_text())
        self.assertNotIn("export LB_USER='guest'", Path(self.env_file).read_text())

        self.run_cli("lhost", "set", "10.10.14.20")
        self.run_cli("lport", "set", "4444")
        self.assertEqual(self.env_value("LHOST"), "10.10.14.20")
        self.assertEqual(self.env_value("LPORT"), "4444")
        status = self.run_cli("status").stdout
        self.assertIn("LB_TARGET  #2 10.10.10.25", status)
        self.assertIn("LB_DOMAIN  #1 corp.local", status)
        self.assertIn("LPORT   4444", status)

        env_out = self.run_cli("env").stdout
        self.assertIn("export LB_TARGET=10.10.10.25", env_out)
        self.assertIn("export LPORT=4444", env_out)

        self.run_cli("target", "rm", "2")
        self.assertIn("unset LB_TARGET", Path(self.env_file).read_text())
        self.run_cli("lhost", "clear")
        self.assertEqual(self.env_value("LHOST"), "")

    def test_cli_errors_and_tui_non_tty(self):
        result = self.run_cli("lport", "set", "99999", check=False)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("invalid port", result.stderr)
        self.run_cli("target", "add", "10.10.10.10")
        result = self.run_cli("target", "add", "10.10.10.10", check=False)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("already exists", result.stderr)
        result = self.run_cli("tui", check=False)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("interactive terminal", result.stderr)
        # Running lootbox with no arguments also starts the TUI.
        result = self.run_cli(check=False)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("interactive terminal", result.stderr)


if __name__ == "__main__":
    unittest.main()
