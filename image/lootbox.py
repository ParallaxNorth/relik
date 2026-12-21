#!/usr/bin/env python3
"""lootbox - lightweight pentest environment and loot store.

Manage active pentest variables (LB_TARGET, LB_DOMAIN, LB_USER/LB_PASS, LHOST, LPORT)
through a JSON store and shell env file, with a small curses TUI.
"""

import argparse
import curses
import getpass
import json
import locale
import os
import shlex
import sys
import tempfile

STATE_VERSION = 1
DEFAULT_STATE_DIR = os.path.join(".local", "share", "lootbox")

KINDS = {
    "target": {
        "entries": "targets",
        "active": "active_target",
        "label": "target",
        "title": "Targets",
        "var": "LB_TARGET",
    },
    "domain": {
        "entries": "domains",
        "active": "active_domain",
        "label": "domain",
        "title": "Domains",
        "var": "LB_DOMAIN",
    },
    "cred": {
        "entries": "credentials",
        "active": "active_credential",
        "label": "credential",
        "title": "Credentials",
        "var": "LB_USER/LB_PASS",
    },
}


class LootboxError(Exception):
    """User-facing error."""


def default_state():
    return {
        "version": STATE_VERSION,
        "targets": [],
        "active_target": None,
        "domains": [],
        "active_domain": None,
        "credentials": [],
        "active_credential": None,
        "lhost": "",
        "lport": "",
    }


def state_file_path():
    override = os.environ.get("LOOTBOX_STATE", "").strip()
    if override:
        return os.path.abspath(os.path.expanduser(override))
    xdg = os.environ.get("XDG_DATA_HOME", "").strip()
    base = os.path.expanduser(xdg) if xdg else os.path.join(
        os.path.expanduser("~"), DEFAULT_STATE_DIR
    )
    return os.path.join(base, "lootbox.json")


def env_file_path_for(state_path=None):
    override = os.environ.get("LOOTBOX_ENV_FILE", "").strip()
    if override:
        return os.path.abspath(os.path.expanduser(override))
    if state_path is None:
        state_path = state_file_path()
    return os.path.join(os.path.dirname(os.path.abspath(state_path)), "env.sh")


def ensure_parent_dir(path):
    parent = os.path.dirname(os.path.abspath(path))
    os.makedirs(parent, mode=0o700, exist_ok=True)


def atomic_write(path, content, mode=0o600):
    ensure_parent_dir(path)
    parent = os.path.dirname(os.path.abspath(path))
    fd, tmp = tempfile.mkstemp(prefix="." + os.path.basename(path) + ".", dir=parent)
    try:
        os.fchmod(fd, mode)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fd = -1
            fh.write(content)
            fh.flush()
            os.fsync(fh.fileno())
        os.replace(tmp, path)
    except Exception:
        if fd >= 0:
            os.close(fd)
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def _normalize_state(data):
    if not isinstance(data, dict):
        raise LootboxError("state file is not a JSON object")
    state = default_state()
    state.update(data)
    state["version"] = STATE_VERSION

    for key in ("targets", "domains", "credentials"):
        entries = state.get(key)
        if entries is None:
            entries = []
        if not isinstance(entries, list):
            raise LootboxError(f"state field '{key}' must be a list")
        normalized = []
        seen_ids = set()
        for entry in entries:
            if not isinstance(entry, dict):
                raise LootboxError(f"state field '{key}' contains a non-object entry")
            try:
                entry_id = int(entry.get("id"))
            except (TypeError, ValueError):
                raise LootboxError(f"state field '{key}' contains an entry without an integer id")
            if entry_id in seen_ids:
                raise LootboxError(f"state field '{key}' has duplicate id #{entry_id}")
            seen_ids.add(entry_id)
            item = dict(entry)
            item["id"] = entry_id
            item["note"] = str(item.get("note") or "")
            if key == "credentials":
                item["username"] = str(item.get("username") or "")
                item["password"] = str(item.get("password") or "")
            else:
                item["value"] = str(item.get("value") or "")
            normalized.append(item)
        state[key] = normalized

    for active_key in ("active_target", "active_domain", "active_credential"):
        value = state.get(active_key)
        if value is None or value == "":
            state[active_key] = None
        else:
            try:
                state[active_key] = int(value)
            except (TypeError, ValueError):
                state[active_key] = None

    state["lhost"] = str(state.get("lhost") or "")
    state["lport"] = str(state.get("lport") or "")
    return state


def load_state(path=None):
    if path is None:
        path = state_file_path()
    if not os.path.exists(path):
        return default_state()
    try:
        with open(path, "r", encoding="utf-8") as fh:
            data = json.load(fh)
    except OSError as exc:
        raise LootboxError(f"could not read state file '{path}': {exc}")
    except json.JSONDecodeError as exc:
        raise LootboxError(f"could not parse state file '{path}': {exc}")
    return _normalize_state(data)


def shell_env_script(state):
    lines = [
        "# Generated by lootbox; do not edit.",
    ]

    target = active_entry(state, "target")
    if target is not None:
        lines.append("export LB_TARGET=" + shlex.quote(target["value"]))
    else:
        lines.append("unset LB_TARGET")

    domain = active_entry(state, "domain")
    if domain is not None:
        lines.append("export LB_DOMAIN=" + shlex.quote(domain["value"]))
    else:
        lines.append("unset LB_DOMAIN")

    cred = active_entry(state, "cred")
    if cred is not None:
        lines.append("export LB_USER=" + shlex.quote(cred["username"]))
        lines.append("export LB_PASS=" + shlex.quote(cred["password"]))
    else:
        lines.append("unset LB_USER")
        lines.append("unset LB_PASS")

    if state.get("lhost", "") != "":
        lines.append("export LHOST=" + shlex.quote(state["lhost"]))
    else:
        lines.append("unset LHOST")

    if state.get("lport", "") != "":
        lines.append("export LPORT=" + shlex.quote(state["lport"]))
    else:
        lines.append("unset LPORT")

    return "\n".join(lines) + "\n"


def write_env_file(state, state_path=None):
    path = env_file_path_for(state_path)
    content = shell_env_script(state)
    try:
        with open(path, "r", encoding="utf-8") as fh:
            if fh.read() == content:
                os.chmod(path, 0o600)
                return path
    except OSError:
        pass
    atomic_write(path, content, 0o600)
    return path


def save_state(state, path=None):
    if path is None:
        path = state_file_path()
    content = json.dumps(state, indent=2, ensure_ascii=False) + "\n"
    atomic_write(path, content, 0o600)
    write_env_file(state, path)
    return path


def entries_for(state, kind):
    return state[KINDS[kind]["entries"]]


def active_id_for(state, kind):
    return state[KINDS[kind]["active"]]


def active_entry(state, kind):
    active_id = active_id_for(state, kind)
    if active_id is None:
        return None
    for entry in entries_for(state, kind):
        if entry["id"] == active_id:
            return entry
    return None


def next_id(entries):
    return max((entry["id"] for entry in entries), default=0) + 1


def _clean_line(value, label):
    text = str(value).strip()
    if not text:
        raise LootboxError(f"{label} cannot be empty")
    if "\n" in text or "\r" in text:
        raise LootboxError(f"{label} must be a single line")
    return text


def _clean_note(note):
    if note is None:
        return ""
    text = str(note).strip()
    return text.replace("\r\n", " ").replace("\n", " ").replace("\r", " ")


def _add_value_entry(state, kind, value, note="", activate=False):
    value = _clean_line(value, KINDS[kind]["label"])
    entries = entries_for(state, kind)
    for existing in entries:
        if existing["value"] == value:
            raise LootboxError(
                f"{KINDS[kind]['label']} '{value}' already exists (#{existing['id']})"
            )
    entry = {"id": next_id(entries), "value": value, "note": _clean_note(note)}
    entries.append(entry)
    if activate or active_entry(state, kind) is None:
        state[KINDS[kind]["active"]] = entry["id"]
    return entry


def add_target(state, value, note="", activate=False):
    return _add_value_entry(state, "target", value, note, activate)


def add_domain(state, value, note="", activate=False):
    return _add_value_entry(state, "domain", value, note, activate)


def add_credential(state, username, password, note="", activate=False):
    username = _clean_line(username, "username")
    password = "" if password is None else str(password)
    entries = entries_for(state, "cred")
    for existing in entries:
        if existing["username"] == username and existing["password"] == password:
            raise LootboxError(
                f"credential '{username}' already exists (#{existing['id']})"
            )
    entry = {
        "id": next_id(entries),
        "username": username,
        "password": password,
        "note": _clean_note(note),
    }
    entries.append(entry)
    if activate or active_entry(state, "cred") is None:
        state["active_credential"] = entry["id"]
    return entry


def find_entry(state, kind, entry_id):
    for entry in entries_for(state, kind):
        if entry["id"] == entry_id:
            return entry
    raise LootboxError(f"{KINDS[kind]['label']} #{entry_id} not found")


def use_entry(state, kind, entry_id):
    entry = find_entry(state, kind, entry_id)
    state[KINDS[kind]["active"]] = entry["id"]
    return entry


def unset_active(state, kind):
    state[KINDS[kind]["active"]] = None


def delete_entry(state, kind, entry_id):
    entry = find_entry(state, kind, entry_id)
    entries_for(state, kind).remove(entry)
    if active_id_for(state, kind) == entry_id:
        state[KINDS[kind]["active"]] = None
    return entry


def set_note(state, kind, entry_id, note):
    entry = find_entry(state, kind, entry_id)
    entry["note"] = _clean_note(note)
    return entry


def set_lhost(state, value):
    state["lhost"] = _clean_line(value, "LHOST")
    return state["lhost"]


def clear_lhost(state):
    state["lhost"] = ""


def set_lport(state, value):
    text = str(value).strip()
    try:
        port = int(text)
    except ValueError:
        raise LootboxError(f"invalid port '{value}' (use 1-65535)")
    if not 1 <= port <= 65535:
        raise LootboxError(f"invalid port '{value}' (use 1-65535)")
    state["lport"] = str(port)
    return state["lport"]


def clear_lport(state):
    state["lport"] = ""


def describe_entry(kind, entry):
    if kind == "cred":
        text = f"{entry['username']} / {entry['password'] if entry['password'] else '(empty)'}"
    else:
        text = entry["value"]
    if entry.get("note"):
        text += f" - {entry['note']}"
    return text


def print_collection(state, kind):
    entries = entries_for(state, kind)
    label = KINDS[kind]["label"]
    if not entries:
        print(f"No {label}s yet.")
        return
    active_id = active_id_for(state, kind)
    for entry in entries:
        marker = "*" if entry["id"] == active_id else " "
        print(f"  {marker} #{entry['id']:<3} {describe_entry(kind, entry)}")


def cmd_status(args, state, state_path):
    print(f"State: {state_path}")
    print(f"Env:   {env_file_path_for(state_path)}")
    print()
    target = active_entry(state, "target")
    if target:
        print(f"LB_TARGET  #{target['id']} {target['value']}" + (
            f" - {target['note']}" if target["note"] else ""
        ))
    else:
        print("LB_TARGET  (unset)")

    domain = active_entry(state, "domain")
    if domain:
        print(f"LB_DOMAIN  #{domain['id']} {domain['value']}" + (
            f" - {domain['note']}" if domain["note"] else ""
        ))
    else:
        print("LB_DOMAIN  (unset)")

    cred = active_entry(state, "cred")
    if cred:
        note = f" - {cred['note']}" if cred["note"] else ""
        print(f"LB_USER    #{cred['id']} {cred['username']}{note}")
        print(f"LB_PASS    {cred['password'] if cred['password'] else '(empty)'}")
    else:
        print("LB_USER    (unset)")
        print("LB_PASS    (unset)")

    print(f"LHOST   {state['lhost'] if state['lhost'] else '(unset)'}")
    print(f"LPORT   {state['lport'] if state['lport'] else '(unset)'}")
    return 0


def cmd_env(args, state, state_path):
    sys.stdout.write(shell_env_script(state))
    return 0


def cmd_collection(args, state, state_path):
    kind = args.kind
    action = args.action or "list"
    label = KINDS[kind]["label"]

    if action == "list":
        print_collection(state, kind)
        return 0

    if action == "add":
        if kind == "cred":
            password = args.password
            if password is None:
                password = getpass.getpass("Password (blank for none): ") if sys.stdin.isatty() else ""
            entry = add_credential(state, args.username, password, args.note, args.active)
        else:
            entry = _add_value_entry(state, kind, args.value, args.note, args.active)
        save_state(state, state_path)
        active = active_id_for(state, kind) == entry["id"]
        suffix = " (active)" if active else ""
        print(f"Added {label} #{entry['id']}: {describe_entry(kind, entry)}{suffix}")
        return 0

    if action == "use":
        entry = use_entry(state, kind, args.id)
        save_state(state, state_path)
        print(f"Active {label} is now #{entry['id']}: {describe_entry(kind, entry)}")
        return 0

    if action == "note":
        entry = set_note(state, kind, args.id, " ".join(args.text))
        save_state(state, state_path)
        print(f"Updated note for {label} #{entry['id']}")
        return 0

    if action == "rm":
        entry = delete_entry(state, kind, args.id)
        save_state(state, state_path)
        print(f"Removed {label} #{entry['id']}: {describe_entry(kind, entry)}")
        return 0

    if action == "unset":
        unset_active(state, kind)
        save_state(state, state_path)
        print(f"Cleared active {label}")
        return 0

    raise LootboxError(f"unknown {label} action '{action}'")


def cmd_lhost(args, state, state_path):
    action = args.action or "show"
    if action == "show":
        print(f"LHOST={state['lhost']}" if state["lhost"] else "LHOST is unset")
        return 0
    if action == "set":
        value = set_lhost(state, args.value)
        save_state(state, state_path)
        print(f"LHOST={value}")
        return 0
    if action == "clear":
        clear_lhost(state)
        save_state(state, state_path)
        print("Cleared LHOST")
        return 0
    raise LootboxError(f"unknown lhost action '{action}'")


def cmd_lport(args, state, state_path):
    action = args.action or "show"
    if action == "show":
        print(f"LPORT={state['lport']}" if state["lport"] else "LPORT is unset")
        return 0
    if action == "set":
        value = set_lport(state, args.value)
        save_state(state, state_path)
        print(f"LPORT={value}")
        return 0
    if action == "clear":
        clear_lport(state)
        save_state(state, state_path)
        print("Cleared LPORT")
        return 0
    raise LootboxError(f"unknown lport action '{action}'")


class LootboxTUI:
    def __init__(self, stdscr, state, state_path):
        self.stdscr = stdscr
        self.state = state
        self.state_path = state_path
        self.cursor = 0
        self.top = 0
        self.message = "Use arrow keys to browse."

    def save(self):
        save_state(self.state, self.state_path)

    def rows(self):
        rows = []
        for kind in ("target", "domain", "cred"):
            for entry in entries_for(self.state, kind):
                rows.append((kind, entry))
        rows.append(("lhost", None))
        rows.append(("lport", None))
        return rows

    def build_lines(self):
        lines = [
            ("lootbox - pentest environment", None, curses.A_BOLD),
            (f"State: {self.state_path}", None, 0),
            ("", None, 0),
        ]
        line_for_row = {}
        row_index = 0
        cursor = self.cursor

        def styled_row(kind, entry, text):
            nonlocal row_index
            attr = curses.A_REVERSE if row_index == cursor else 0
            line_for_row[row_index] = len(lines)
            lines.append((text, row_index, attr))
            row_index += 1

        for kind in ("target", "domain", "cred"):
            entries = entries_for(self.state, kind)
            lines.append((f"{KINDS[kind]['title']} ({len(entries)})", None, curses.A_BOLD))
            if not entries:
                lines.append(("    (none)", None, 0))
            active_id = active_id_for(self.state, kind)
            for entry in entries:
                marker = "*" if entry["id"] == active_id else " "
                sel = ">" if row_index == cursor else " "
                if kind == "cred":
                    password = entry["password"] if entry["password"] else "(empty)"
                    text = f" {sel} {marker} #{entry['id']:<3} {entry['username']} / {password}"
                else:
                    text = f" {sel} {marker} #{entry['id']:<3} {entry['value']}"
                if entry.get("note"):
                    text += f"  - {entry['note']}"
                styled_row(kind, entry, text)

        lines.append(("Settings", None, curses.A_BOLD))
        for kind, label in (("lhost", "LHOST"), ("lport", "LPORT")):
            sel = ">" if row_index == cursor else " "
            value = self.state[kind] if self.state[kind] else "(unset)"
            styled_row(kind, None, f" {sel}     {label} = {value}")
        return lines, line_for_row

    @staticmethod
    def safe_addstr(stdscr, y, x, text, attr, width):
        try:
            stdscr.addnstr(y, x, text, max(0, width - x - 1), attr)
        except curses.error:
            pass

    def draw(self):
        height, width = self.stdscr.getmaxyx()
        self.stdscr.erase()
        if height < 6 or width < 20:
            self.safe_addstr(self.stdscr, 0, 0, "Terminal too small. Press q to quit.", 0, width)
            self.stdscr.refresh()
            return
        rows = self.rows()
        if self.cursor >= len(rows):
            self.cursor = max(0, len(rows) - 1)
        lines, line_for_row = self.build_lines()
        visible = height - 3
        cursor_line = line_for_row.get(self.cursor, 0)
        if cursor_line < self.top:
            self.top = cursor_line
        if cursor_line >= self.top + visible:
            self.top = cursor_line - visible + 1
        max_top = max(0, len(lines) - visible)
        if self.top > max_top:
            self.top = max_top
        if self.top < 0:
            self.top = 0

        for offset in range(visible):
            index = self.top + offset
            if index >= len(lines):
                break
            text, row_index, attr = lines[index]
            if row_index == self.cursor:
                attr = attr | curses.A_REVERSE
            self.safe_addstr(self.stdscr, offset, 0, text, attr, width)

        self.safe_addstr(self.stdscr, height - 2, 0, self.message, 0, width)
        help_line = "Up/Down/j/k move  Enter select/edit  a add  e note  x delete  u unset  q quit"
        self.safe_addstr(self.stdscr, height - 1, 0, help_line, 0, width)
        self.stdscr.refresh()

    def prompt(self, label):
        height, width = self.stdscr.getmaxyx()
        y = height - 1
        self.stdscr.move(y, 0)
        self.stdscr.clrtoeol()
        self.safe_addstr(self.stdscr, y, 0, label, curses.A_BOLD, width)
        self.stdscr.move(y, min(len(label), max(0, width - 1)))
        self.stdscr.refresh()
        curses.curs_set(1)
        curses.echo()
        try:
            raw = self.stdscr.getstr(y, min(len(label), max(0, width - 1)), 512)
        except KeyboardInterrupt:
            raw = b""
        finally:
            curses.noecho()
            curses.curs_set(0)
        if isinstance(raw, bytes):
            return raw.decode("utf-8", "replace").strip()
        return str(raw).strip()

    def set_setting(self, kind):
        label = "LHOST" if kind == "lhost" else "LPORT"
        value = self.prompt(f"{label} (blank clears): ")
        try:
            if value == "":
                if kind == "lhost":
                    clear_lhost(self.state)
                else:
                    clear_lport(self.state)
                self.message = f"Cleared {label}"
            else:
                if kind == "lhost":
                    value = set_lhost(self.state, value)
                else:
                    value = set_lport(self.state, value)
                self.message = f"{label} set to {value}"
            self.save()
        except LootboxError as exc:
            self.message = str(exc)

    def on_activate(self, row):
        kind, entry = row
        if kind in ("lhost", "lport"):
            self.set_setting(kind)
            return
        try:
            entry = use_entry(self.state, kind, entry["id"])
            self.save()
            self.message = f"Active {KINDS[kind]['label']} is now #{entry['id']}: {describe_entry(kind, entry)}"
        except LootboxError as exc:
            self.message = str(exc)

    def on_add(self):
        choice = self.prompt("Add (t)arget, (d)omain, or (c)redential? ").lower()
        if not choice:
            return
        kind = {
            "t": "target",
            "target": "target",
            "d": "domain",
            "domain": "domain",
            "c": "cred",
            "cred": "cred",
            "credential": "cred",
        }.get(choice)
        if kind is None:
            self.message = "Unknown entry type"
            return
        try:
            if kind == "cred":
                username = self.prompt("Username: ")
                if not username:
                    self.message = "Username cannot be empty"
                    return
                password = self.prompt("Password (blank for none): ")
                note = self.prompt("Note (optional): ")
                entry = add_credential(self.state, username, password, note)
            else:
                value = self.prompt(f"{KINDS[kind]['label'].capitalize()} value: ")
                if not value:
                    self.message = f"{KINDS[kind]['label'].capitalize()} cannot be empty"
                    return
                note = self.prompt("Note (optional): ")
                entry = _add_value_entry(self.state, kind, value, note)
            self.save()
            self.message = f"Added {KINDS[kind]['label']} #{entry['id']}: {describe_entry(kind, entry)}"
        except LootboxError as exc:
            self.message = str(exc)

    def on_note(self, row):
        kind, entry = row
        if kind in ("lhost", "lport"):
            self.set_setting(kind)
            return
        note = self.prompt(f"Note for {KINDS[kind]['label']} #{entry['id']} (blank clears): ")
        try:
            set_note(self.state, kind, entry["id"], note)
            self.save()
            self.message = f"Updated note for {KINDS[kind]['label']} #{entry['id']}"
        except LootboxError as exc:
            self.message = str(exc)

    def on_delete(self, row):
        kind, entry = row
        if kind in ("lhost", "lport"):
            label = "LHOST" if kind == "lhost" else "LPORT"
            confirm = self.prompt(f"Clear {label}? [y/N]: ").lower()
            if confirm in ("y", "yes"):
                if kind == "lhost":
                    clear_lhost(self.state)
                else:
                    clear_lport(self.state)
                try:
                    self.save()
                except LootboxError as exc:
                    self.message = str(exc)
                    return
                self.message = f"Cleared {label}"
            return
        confirm = self.prompt(f"Delete {KINDS[kind]['label']} #{entry['id']}? [y/N]: ").lower()
        if confirm not in ("y", "yes"):
            self.message = "Delete cancelled"
            return
        try:
            entry = delete_entry(self.state, kind, entry["id"])
            self.save()
            self.message = f"Deleted {KINDS[kind]['label']} #{entry['id']}"
        except LootboxError as exc:
            self.message = str(exc)

    def on_unset(self, row):
        kind, entry = row
        if kind == "lhost":
            clear_lhost(self.state)
            try:
                self.save()
            except LootboxError as exc:
                self.message = str(exc)
                return
            self.message = "Cleared LHOST"
            return
        if kind == "lport":
            clear_lport(self.state)
            try:
                self.save()
            except LootboxError as exc:
                self.message = str(exc)
                return
            self.message = "Cleared LPORT"
            return
        unset_active(self.state, kind)
        try:
            self.save()
        except LootboxError as exc:
            self.message = str(exc)
            return
        self.message = f"Cleared active {KINDS[kind]['label']}"

    def run(self):
        curses.curs_set(0)
        self.stdscr.keypad(True)
        while True:
            rows = self.rows()
            if self.cursor >= len(rows):
                self.cursor = max(0, len(rows) - 1)
            self.draw()
            try:
                ch = self.stdscr.getch()
            except KeyboardInterrupt:
                break
            if ch == curses.KEY_RESIZE:
                self.top = 0
                continue
            if ch in (ord("q"),):
                break
            if ch in (curses.KEY_UP, ord("k")):
                self.cursor = (self.cursor - 1) % len(rows)
            elif ch in (curses.KEY_DOWN, ord("j")):
                self.cursor = (self.cursor + 1) % len(rows)
            elif ch in (curses.KEY_ENTER, 10, 13, ord(" ")):
                self.on_activate(rows[self.cursor])
            elif ch == ord("a"):
                self.on_add()
            elif ch == ord("e"):
                self.on_note(rows[self.cursor])
            elif ch == ord("x"):
                self.on_delete(rows[self.cursor])
            elif ch == ord("u"):
                self.on_unset(rows[self.cursor])


def run_tui(state, state_path):
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        raise LootboxError("lootbox tui requires an interactive terminal")
    try:
        locale.setlocale(locale.LC_ALL, "")
    except locale.Error:
        pass
    try:
        curses.wrapper(lambda stdscr: LootboxTUI(stdscr, state, state_path).run())
    except curses.error as exc:
        raise LootboxError(f"TUI error: {exc}")


def cmd_tui(args, state, state_path):
    run_tui(state, state_path)
    return 0


def build_parser():
    parser = argparse.ArgumentParser(
        prog="lootbox",
        description=(
            "Manage pentest environment variables and loot "
            "(LB_TARGET, LB_DOMAIN, LB_USER/LB_PASS, LHOST, LPORT)."
        ),
    )
    parser.add_argument("--version", action="version", version="lootbox 1.0")
    sub = parser.add_subparsers(dest="command")

    status_parser = sub.add_parser("status", aliases=["show"], help="show active values")
    status_parser.set_defaults(handler=cmd_status)

    env_parser = sub.add_parser("env", help="print shell exports for active values")
    env_parser.set_defaults(handler=cmd_env)

    tui_parser = sub.add_parser("tui", help="browse and edit loot in a curses TUI")
    tui_parser.set_defaults(handler=cmd_tui)

    def add_collection(name, aliases, kind, credential=False):
        p = sub.add_parser(name, aliases=aliases, help=f"manage {kind} entries")
        p.set_defaults(kind=kind)
        actions = p.add_subparsers(dest="action")

        add_p = actions.add_parser("add", help=f"add a {kind} entry")
        if credential:
            add_p.add_argument("username", help="username")
            add_p.add_argument(
                "-p", "--password", "--pass", dest="password", default=None,
                help="password (prompted if omitted on a terminal)",
            )
        else:
            add_p.add_argument("value", help=f"{kind} value")
        add_p.add_argument("--note", default="", help="short note")
        add_p.add_argument("--active", action="store_true", help="select the new entry as active")
        add_p.set_defaults(action="add")

        list_p = actions.add_parser("list", aliases=["ls"], help=f"list {kind} entries")
        list_p.set_defaults(action="list")

        use_p = actions.add_parser("use", help="select an entry as active")
        use_p.add_argument("id", type=int, help="entry id")
        use_p.set_defaults(action="use")

        note_p = actions.add_parser("note", help="set or clear an entry note")
        note_p.add_argument("id", type=int, help="entry id")
        note_p.add_argument("text", nargs="*", help="note text (omit to clear)")
        note_p.set_defaults(action="note")

        rm_p = actions.add_parser("rm", aliases=["remove", "delete", "del"], help="delete an entry")
        rm_p.add_argument("id", type=int, help="entry id")
        rm_p.set_defaults(action="rm")

        unset_p = actions.add_parser("unset", aliases=["clear", "none"], help="clear the active entry")
        unset_p.set_defaults(action="unset")
        p.set_defaults(handler=cmd_collection)
        return p

    add_collection("target", ["t", "targets"], "target")
    add_collection("domain", ["d", "domains"], "domain")
    add_collection("cred", ["c", "creds", "credentials"], "cred", credential=True)

    lhost_p = sub.add_parser("lhost", aliases=["lh"], help="set LHOST (listening host)")
    lhost_actions = lhost_p.add_subparsers(dest="action")
    lhost_set = lhost_actions.add_parser("set", help="set LHOST")
    lhost_set.add_argument("value", help="host/IP to listen on")
    lhost_set.set_defaults(action="set")
    lhost_clear = lhost_actions.add_parser("clear", aliases=["unset"], help="clear LHOST")
    lhost_clear.set_defaults(action="clear")
    lhost_show = lhost_actions.add_parser("show", help="show LHOST")
    lhost_show.set_defaults(action="show")
    lhost_p.set_defaults(handler=cmd_lhost)

    lport_p = sub.add_parser("lport", aliases=["lp"], help="set LPORT (listening port)")
    lport_actions = lport_p.add_subparsers(dest="action")
    lport_set = lport_actions.add_parser("set", help="set LPORT")
    lport_set.add_argument("value", help="port (1-65535)")
    lport_set.set_defaults(action="set")
    lport_clear = lport_actions.add_parser("clear", aliases=["unset"], help="clear LPORT")
    lport_clear.set_defaults(action="clear")
    lport_show = lport_actions.add_parser("show", help="show LPORT")
    lport_show.set_defaults(action="show")
    lport_p.set_defaults(handler=cmd_lport)

    return parser


def main(argv=None):
    parser = build_parser()
    args = parser.parse_args(argv)
    state_path = state_file_path()
    try:
        state = load_state(state_path)
        if os.path.exists(state_path):
            write_env_file(state, state_path)
        handler = getattr(args, "handler", None)
        if handler is None:
            handler = cmd_tui
        result = handler(args, state, state_path)
        return int(result or 0)
    except LootboxError as exc:
        print(f"lootbox: error: {exc}", file=sys.stderr)
        return 1
    except BrokenPipeError:
        return 0


if __name__ == "__main__":
    sys.exit(main())
