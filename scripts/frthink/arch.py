"""Architecture boundary and ratchet checks for Frthink Desktop."""
from __future__ import annotations

import json
import re
from collections.abc import Iterable, Iterator
from dataclasses import dataclass
from pathlib import Path

from .project import Project

BUDGET_RELPATH = Path("scripts/frthink/arch_budget.json")
MODULE_PREFIX = "frthink/"

_IMPORT_BLOCK_RE = re.compile(r"import\s*\((.*?)\)", re.DOTALL)
_IMPORT_SINGLE_RE = re.compile(r'^\s*import\s+(?:[A-Za-z0-9_.]+\s+)?"([^"]+)"', re.MULTILINE)
_IMPORT_PATH_RE = re.compile(r'"([^"]+)"')

# Matches Go line comments, block comments, raw strings, interpreted strings, and
# rune literals in a single pass so metric regexes never count non-code text.
_GO_NON_CODE_RE = re.compile(
    r"//[^\n]*"
    r"|/\*.*?\*/"
    r"|`[^`]*`"
    r'|"(?:\\.|[^"\\])*"'
    r"|'(?:\\.|[^'\\])*'",
    re.DOTALL,
)

# Lexer used for structural metrics. Comments are skipped, literals become a
# single placeholder token that still participates in Go semicolon insertion,
# and newlines are preserved so struct fields can be split like go/parser does.
_GO_LEX_RE = re.compile(
    r"(?P<line_comment>//[^\n]*)"
    r"|(?P<block_comment>/\*.*?\*/)"
    r"|(?P<raw_string>`[^`]*`)"
    r'|(?P<string>"(?:\\.|[^"\\])*")'
    r"|(?P<rune>'(?:\\.|[^'\\])*')"
    r"|(?P<newline>\n)"
    r"|(?P<ident>[^\W\d]\w*)"
    r"|(?P<number>\d[\w.]*)"
    r"|(?P<punct>[{}()\[\]*.,;:=<>~+\-/%&|!^])"
    r"|(?P<other>.)",
    re.DOTALL | re.UNICODE,
)
_LITERAL_TOKEN = "\x00lit"
_GO_PAIRS = {"(": ")", "[": "]", "{": "}"}
_GO_PARAM_TYPE_KEYWORDS = frozenset({"func", "map", "chan", "struct", "interface"})

_APP_METHOD_RE = re.compile(r"^func\s*\(\s*\w+\s*\*App\s*\)\s*[A-Za-z_]", re.MULTILINE)
_SESSION_METHOD_RE = re.compile(r"^func\s*\(\s*\w+\s*\*Session\s*\)\s*[A-Za-z_]", re.MULTILINE)
_INVALIDATE_RE = re.compile(r"\.Invalidate\(")
_LLM_CALL_RE = re.compile(r"\bllm\.")
_STORE_CALL_RE = re.compile(r"\bstore\.|\ba\.store\.")
_ENGINE_ALIAS_RE = re.compile(r"^type\s+[A-Za-z_][A-Za-z0-9_]*\s*=", re.MULTILINE)
_TEST_TIME_SLEEP_RE = re.compile(r"\btime\s*\.\s*Sleep\s*\(")
_TEST_CONTEXT_BACKGROUND_RE = re.compile(r"\bcontext\s*\.\s*Background\s*\(")
_APP_BUSINESS_CORE = frozenset(
    {
        "frthink/internal/core/distill",
        "frthink/internal/core/enhance",
        "frthink/internal/core/prompts",
        "frthink/internal/core/revision",
        "frthink/internal/core/roleplay",
        "frthink/internal/core/workflow",
    }
)
_REACTIVE_PATTERNS: dict[str, re.Pattern[str]] = {
    "ui.NewStore": re.compile(r"\bui\.NewStore\b"),
    "ui.ForStore": re.compile(r"\bui\.ForStore\b"),
    "ui.NewMemo": re.compile(r"\bui\.NewMemo(?:Func)?\b"),
    "ui.NewSelector": re.compile(r"\bui\.NewSelector\b"),
    "ui.DialogFor": re.compile(r"\bui\.DialogFor\b"),
    "ui.Watch": re.compile(r"\bui\.Watch\b"),
}


@dataclass(frozen=True, slots=True)
class BoundaryRule:
    """Declarative layer import restriction mirroring .golangci.yml depguard rules."""

    name: str
    label: str
    roots: tuple[str, ...]
    direct_only: bool = False
    subpackages_only: bool = False
    deny_exact: frozenset[str] = frozenset()
    deny_prefixes: tuple[str, ...] = ()

    def denies(self, imp: str) -> bool:
        if imp in self.deny_exact:
            return True
        return any(imp == prefix or imp.startswith(f"{prefix}/") for prefix in self.deny_prefixes)


BOUNDARY_RULES: tuple[BoundaryRule, ...] = (
    BoundaryRule(
        name="core-no-ui",
        label="core/engine package",
        roots=("internal/core", "internal/engine"),
        deny_prefixes=(
            "github.com/egoist/mygo",
            "frthink/internal/app",
            "frthink/internal/kit",
            "frthink/internal/design",
            "frthink/internal/filedialog",
        ),
    ),
    BoundaryRule(
        name="app-no-direct-core-io",
        label="app package",
        roots=("internal/app",),
        direct_only=True,
        deny_prefixes=(
            "frthink/internal/core/llm",
            "frthink/internal/core/pccore",
            "frthink/internal/core/archive",
            "frthink/internal/core/backup",
            "frthink/internal/core/store",
        ),
    ),
    BoundaryRule(
        name="subviews-pure",
        label="view subpackage",
        roots=("internal/app",),
        subpackages_only=True,
        deny_exact=frozenset({"frthink/internal/app"}),
        deny_prefixes=(
            "frthink/internal/core/llm",
            "frthink/internal/core/store",
            "frthink/internal/core/pccore",
            "frthink/internal/core/archive",
            "frthink/internal/core/backup",
        ),
    ),
    BoundaryRule(
        name="kit-design-pure",
        label="shared UI layer",
        roots=("internal/kit", "internal/design"),
        deny_prefixes=(
            "frthink/internal/app",
            "frthink/internal/core/llm",
            "frthink/internal/core/store",
            "frthink/internal/core/pccore",
            "frthink/internal/core/archive",
            "frthink/internal/core/backup",
            "frthink/internal/core/prompts",
        ),
    ),
)


@dataclass(frozen=True, slots=True)
class ArchReport:
    """Measured architectural metrics and boundary violations."""

    metrics: dict[str, int]
    reactive: dict[str, int]
    boundary_errors: tuple[str, ...]
    ratchet_errors: tuple[str, ...]
    improvements: tuple[str, ...]
    oversized: tuple[tuple[str, int], ...]

    @property
    def passed(self) -> bool:
        return not (self.boundary_errors or self.ratchet_errors)


def strip_go_comments_and_strings(source: str) -> str:
    """Replace Go comments and literals with spaces while preserving line structure."""

    def blank(match: re.Match[str]) -> str:
        return "".join("\n" if ch == "\n" else " " for ch in match.group(0))

    return _GO_NON_CODE_RE.sub(blank, source)


def _lex_go(source: str) -> list[str]:
    """Tokenize Go source enough for structural metric parsing."""
    tokens: list[str] = []
    for match in _GO_LEX_RE.finditer(source):
        kind = match.lastgroup
        text = match.group(0)
        if kind == "line_comment":
            continue
        if kind == "block_comment":
            # A general comment containing newlines acts like a newline in Go.
            tokens.extend("\n" for _ in range(text.count("\n")))
            continue
        if kind in ("raw_string", "string", "rune"):
            tokens.append(_LITERAL_TOKEN)
            continue
        if kind == "newline":
            tokens.append("\n")
            continue
        if kind == "other" and text.isspace():
            continue
        tokens.append(text)
    return tokens


def _is_go_ident(token: str) -> bool:
    return bool(token) and (token[0] == "_" or token[0].isalpha())


def _next_significant(tokens: list[str], start: int, end: int | None = None) -> int:
    limit = len(tokens) if end is None else end
    while start < limit and tokens[start] == "\n":
        start += 1
    return start


def _matching_token(tokens: list[str], start: int, end: int | None = None) -> int | None:
    limit = len(tokens) if end is None else end
    opener = tokens[start]
    closer = _GO_PAIRS.get(opener)
    if closer is None:
        return None
    depth = 0
    for i in range(start, limit):
        token = tokens[i]
        if token == opener:
            depth += 1
        elif token == closer:
            depth -= 1
            if depth == 0:
                return i
    return None


def _triggers_semicolon(token: str) -> bool:
    if token in (")", "]", "}"):
        return True
    if token == _LITERAL_TOKEN:
        return True
    return _is_go_ident(token) or token[:1].isdigit()


def _strip_type_parens(tokens: list[str]) -> list[str]:
    while len(tokens) >= 2 and tokens[0] == "(":
        close = _matching_token(tokens, 0)
        if close != len(tokens) - 1:
            break
        tokens = tokens[1:-1]
    return tokens


def _is_app_pointer_type(tokens: list[str]) -> bool:
    tokens = _strip_type_parens(list(tokens))
    while tokens and tokens[0] == ".":
        tokens = tokens[1:]
    if len(tokens) < 2 or tokens[0] != "*" or tokens[1] != "App":
        return False
    return len(tokens) == 2 or tokens[2] == "["


def _is_func_type(tokens: list[str]) -> bool:
    tokens = _strip_type_parens(list(tokens))
    if not tokens or tokens[0] != "func":
        return False
    idx = 1
    if idx < len(tokens) and tokens[idx] == "[":
        close = _matching_token(tokens, idx)
        if close is None:
            return False
        idx = close + 1
    return idx < len(tokens) and tokens[idx] == "("


def _struct_fields(tokens: list[str], start: int, end: int) -> list[list[str]]:
    """Split a struct body into direct field declarations."""
    fields: list[list[str]] = []
    current: list[str] = []
    paren = bracket = brace = 0
    for i in range(start, end):
        token = tokens[i]
        if token == "\n":
            if (
                paren == 0
                and bracket == 0
                and brace == 0
                and current
                and _triggers_semicolon(current[-1])
            ):
                fields.append(current)
                current = []
            continue
        if token == ";" and paren == 0 and bracket == 0 and brace == 0:
            if current:
                fields.append(current)
                current = []
            continue
        if token == "(":
            paren += 1
        elif token == ")":
            paren = max(0, paren - 1)
        elif token == "[":
            bracket += 1
        elif token == "]":
            bracket = max(0, bracket - 1)
        elif token == "{":
            brace += 1
        elif token == "}" and brace > 0:
            brace -= 1
        current.append(token)
    if current:
        fields.append(current)
    return fields


def _parse_struct_field(field: list[str]) -> tuple[list[str], list[str], bool]:
    """Return (names, type tokens, embedded) for one direct struct field."""
    tokens = list(field)
    while tokens and tokens[-1] == _LITERAL_TOKEN:
        tokens.pop()
    if not tokens:
        return [], [], False
    if tokens[0] == "*":
        return [], tokens, True
    if not _is_go_ident(tokens[0]):
        return [], tokens, False
    names = [tokens[0]]
    idx = 1
    while idx < len(tokens) and tokens[idx] == ",":
        if idx + 1 >= len(tokens) or not _is_go_ident(tokens[idx + 1]):
            break
        names.append(tokens[idx + 1])
        idx += 2
    if len(names) > 1 or (idx < len(tokens) and tokens[idx] == ","):
        return names, tokens[idx:], False
    if len(tokens) == 1:
        return [], tokens, True
    second = tokens[1]
    if second == ".":
        return [], tokens, True
    if second == "[":
        close = _matching_token(tokens, 1)
        if close == len(tokens) - 1:
            return [], tokens, True
    return names, tokens[1:], False


def _count_app_backrefs(tokens: list[str]) -> int:
    total = 0
    for i, token in enumerate(tokens):
        if token != "struct":
            continue
        open_brace = _next_significant(tokens, i + 1)
        if open_brace >= len(tokens) or tokens[open_brace] != "{":
            continue
        close_brace = _matching_token(tokens, open_brace)
        if close_brace is None:
            continue
        for field in _struct_fields(tokens, open_brace + 1, close_brace):
            names, field_type, embedded = _parse_struct_field(field)
            if not _is_app_pointer_type(field_type):
                continue
            if embedded or not names:
                total += 1
            else:
                total += len(names)
    return total


def _count_func_fields(tokens: list[str], start: int, end: int) -> int:
    total = 0
    for field in _struct_fields(tokens, start, end):
        names, field_type, _ = _parse_struct_field(field)
        if not names or not _is_func_type(field_type):
            continue
        total += len(names)
    return total


def _count_props_spec(tokens: list[str], name_idx: int, end: int) -> tuple[int, int]:
    """Count function props in a `NameProps ... struct { ... }` spec.

    Returns (count, next token index). If the spec is not a struct declaration,
    next index is name_idx + 1 so scanning continues normally.
    """
    next_idx = _next_significant(tokens, name_idx + 1, end)
    if next_idx < end and tokens[next_idx] == "[":
        close = _matching_token(tokens, next_idx, end)
        if close is None:
            return 0, name_idx + 1
        next_idx = _next_significant(tokens, close + 1, end)
    if next_idx >= end or tokens[next_idx] != "struct":
        return 0, name_idx + 1
    brace = _next_significant(tokens, next_idx + 1, end)
    if brace >= end or tokens[brace] != "{":
        return 0, name_idx + 1
    close = _matching_token(tokens, brace, end)
    if close is None:
        return 0, name_idx + 1
    name = tokens[name_idx]
    count = _count_func_fields(tokens, brace + 1, close) if name.endswith("Props") else 0
    return count, close + 1


def _count_grouped_props(tokens: list[str], start: int, end: int) -> int:
    total = 0
    i = start
    while i < end:
        token = tokens[i]
        if token in ("\n", ";"):
            i += 1
            continue
        if _is_go_ident(token):
            count, next_idx = _count_props_spec(tokens, i, end)
            if next_idx > i + 1:
                total += count
                i = next_idx
                continue
        i += 1
    return total


def _count_view_func_props(tokens: list[str]) -> int:
    total = 0
    brace_depth = 0
    i = 0
    while i < len(tokens):
        token = tokens[i]
        if token == "{":
            brace_depth += 1
            i += 1
            continue
        if token == "}":
            brace_depth = max(0, brace_depth - 1)
            i += 1
            continue
        if brace_depth != 0 or token != "type":
            i += 1
            continue
        next_idx = _next_significant(tokens, i + 1)
        if next_idx < len(tokens) and tokens[next_idx] == "(":
            close = _matching_token(tokens, next_idx)
            if close is not None:
                total += _count_grouped_props(tokens, next_idx + 1, close)
                i = close + 1
                continue
        if next_idx < len(tokens) and _is_go_ident(tokens[next_idx]):
            count, end_idx = _count_props_spec(tokens, next_idx, len(tokens))
            if end_idx > next_idx + 1:
                total += count
                i = end_idx
                continue
        i += 1
    return total


def _is_session_pointer_receiver(tokens: list[str]) -> bool:
    tokens = [token for token in tokens if token != "\n"]
    if not tokens:
        return False
    idx = 0
    if _is_go_ident(tokens[0]) and len(tokens) > 1:
        idx = 1
    type_tokens = tokens[idx:]
    return len(type_tokens) >= 2 and type_tokens[0] == "*" and type_tokens[1] == "Session"


def _param_type_tokens(segment: list[str]) -> list[str]:
    tokens = list(segment)
    while tokens and tokens[0] == ".":
        tokens = tokens[1:]
    if not tokens:
        return []
    if tokens[0] in ("*", "(", "[", "<"):
        return tokens
    if not _is_go_ident(tokens[0]):
        return tokens
    if tokens[0] in _GO_PARAM_TYPE_KEYWORDS or len(tokens) == 1:
        return tokens
    second = tokens[1]
    if second == ".":
        if len(tokens) >= 4 and tokens[1:4] == [".", ".", "."]:
            return tokens[1:]
        return tokens
    if second == "[":
        close = _matching_token(tokens, 1)
        if close == len(tokens) - 1:
            return tokens
    return tokens[1:]


def _params_contain_app_pointer(tokens: list[str]) -> bool:
    params = [token for token in tokens if token != "\n"]
    segments: list[list[str]] = []
    current: list[str] = []
    paren = bracket = brace = 0
    for token in params:
        if token == "," and paren == 0 and bracket == 0 and brace == 0:
            segments.append(current)
            current = []
            continue
        if token == "(":
            paren += 1
        elif token == ")":
            paren = max(0, paren - 1)
        elif token == "[":
            bracket += 1
        elif token == "]":
            bracket = max(0, bracket - 1)
        elif token == "{":
            brace += 1
        elif token == "}" and brace > 0:
            brace -= 1
        current.append(token)
    if current:
        segments.append(current)
    return any(_is_app_pointer_type(_param_type_tokens(segment)) for segment in segments)


def _count_session_app_params(tokens: list[str]) -> int:
    total = 0
    for i, token in enumerate(tokens):
        if token != "func":
            continue
        open_recv = _next_significant(tokens, i + 1)
        if open_recv >= len(tokens) or tokens[open_recv] != "(":
            continue
        close_recv = _matching_token(tokens, open_recv)
        if close_recv is None or not _is_session_pointer_receiver(tokens[open_recv + 1 : close_recv]):
            continue
        name_idx = _next_significant(tokens, close_recv + 1)
        if name_idx >= len(tokens) or not _is_go_ident(tokens[name_idx]):
            continue
        open_params = _next_significant(tokens, name_idx + 1)
        if open_params >= len(tokens) or tokens[open_params] != "(":
            continue
        close_params = _matching_token(tokens, open_params)
        if close_params is None:
            continue
        if _params_contain_app_pointer(tokens[open_params + 1 : close_params]):
            total += 1
    return total


def extract_imports(source: str) -> list[str]:
    """Return Go import paths from a source file."""
    found: list[str] = []
    for block in _IMPORT_BLOCK_RE.findall(source):
        for line in block.splitlines():
            code_part = line.split("//", 1)[0]
            found.extend(_IMPORT_PATH_RE.findall(code_part))
    found.extend(_IMPORT_SINGLE_RE.findall(source))
    return found


def iter_prod_go_files(root: Path, *, recursive: bool = True) -> Iterator[Path]:
    """Yield non-test Go source files under root in deterministic order."""
    if root.is_file():
        if root.suffix == ".go" and not root.name.endswith("_test.go"):
            yield root
        return
    if not root.is_dir():
        return
    pattern = root.rglob("*.go") if recursive else root.glob("*.go")
    for path in sorted(pattern):
        if not path.name.endswith("_test.go"):
            yield path


def iter_test_go_files(project: Project) -> Iterator[Path]:
    """Yield test Go source files under the project's Go roots."""
    for path in sorted(project.root.glob("*_test.go")):
        if path.is_file():
            yield path
    for root_name in project.go_roots:
        root = project.root / root_name
        if root.is_file():
            continue
        if not root.is_dir():
            continue
        for path in sorted(root.rglob("*_test.go")):
            if path.is_file():
                yield path


def _rule_target_files(project: Project, rule: BoundaryRule) -> Iterator[Path]:
    for rel_root in rule.roots:
        base = project.root / rel_root
        if not base.exists():
            continue
        if rule.subpackages_only:
            for sub in sorted(p for p in base.iterdir() if p.is_dir()):
                yield from iter_prod_go_files(sub)
        elif rule.direct_only:
            yield from iter_prod_go_files(base, recursive=False)
        else:
            yield from iter_prod_go_files(base)


def load_budget(project: Project) -> dict[str, int]:
    """Load ratchet ceilings from scripts/frthink/arch_budget.json."""
    path = project.root / BUDGET_RELPATH
    if not path.exists():
        return {}
    raw = json.loads(path.read_text(encoding="utf-8"))
    return {str(k): int(v) for k, v in raw.items()}


def save_budget(project: Project, budget: dict[str, int]) -> None:
    """Write ratchet ceilings deterministically."""
    path = project.root / BUDGET_RELPATH
    path.write_text(json.dumps(budget, indent=2) + "\n", encoding="utf-8")


def check_boundaries(
    project: Project,
    rules: Iterable[BoundaryRule] = BOUNDARY_RULES,
) -> list[str]:
    """Verify inward layer dependency rules across internal/ packages."""
    errors: list[str] = []
    for rule in rules:
        for path in _rule_target_files(project, rule):
            rel = path.relative_to(project.root).as_posix()
            source = path.read_text(encoding="utf-8", errors="replace")
            for imp in extract_imports(source):
                if rule.denies(imp):
                    errors.append(f"{rel}: {rule.label} must not import {imp}")
    return errors


def measure(project: Project) -> tuple[dict[str, int], dict[str, int], list[tuple[str, int]]]:
    """Measure coupling metrics, reactive usage, and max file size."""
    app_files = list(iter_prod_go_files(project.root / "internal" / "app", recursive=False))
    app_methods = 0
    session_methods = 0
    app_invalidates = 0
    app_llm_calls = 0
    app_store_calls = 0
    reactive = dict.fromkeys(_REACTIVE_PATTERNS, 0)
    app_backrefs = 0
    session_app_params = 0
    app_core_imports: set[str] = set()
    app_internal_imports: set[str] = set()

    for path in app_files:
        source = path.read_text(encoding="utf-8", errors="replace")
        code = strip_go_comments_and_strings(source)
        tokens = _lex_go(source)
        app_methods += len(_APP_METHOD_RE.findall(code))
        session_methods += len(_SESSION_METHOD_RE.findall(code))
        app_invalidates += len(_INVALIDATE_RE.findall(code))
        app_llm_calls += len(_LLM_CALL_RE.findall(code))
        app_store_calls += len(_STORE_CALL_RE.findall(code))
        app_backrefs += _count_app_backrefs(tokens)
        session_app_params += _count_session_app_params(tokens)
        for imp in extract_imports(source):
            if imp.startswith("frthink/internal/"):
                app_internal_imports.add(imp)
            if imp in _APP_BUSINESS_CORE:
                app_core_imports.add(imp)
        for name, pattern in _REACTIVE_PATTERNS.items():
            reactive[name] += len(pattern.findall(code))

    engine_reexport_aliases = 0
    for path in iter_prod_go_files(project.root / "internal" / "engine"):
        code = strip_go_comments_and_strings(path.read_text(encoding="utf-8", errors="replace"))
        engine_reexport_aliases += len(_ENGINE_ALIAS_RE.findall(code))

    view_func_props = 0
    for package in sorted((project.root / "internal" / "app").glob("*view")):
        if not package.is_dir():
            continue
        for path in iter_prod_go_files(package):
            source = path.read_text(encoding="utf-8", errors="replace")
            view_func_props += _count_view_func_props(_lex_go(source))

    test_time_sleep = 0
    test_context_background = 0
    for path in iter_test_go_files(project):
        code = strip_go_comments_and_strings(path.read_text(encoding="utf-8", errors="replace"))
        test_time_sleep += len(_TEST_TIME_SLEEP_RE.findall(code))
        test_context_background += len(_TEST_CONTEXT_BACKGROUND_RE.findall(code))

    line_limit = load_budget(project).get("max_file_lines", 650)
    max_lines = 0
    oversized: list[tuple[str, int]] = []
    for root_name in project.go_roots:
        for path in iter_prod_go_files(project.root / root_name):
            lines = len(path.read_text(encoding="utf-8", errors="replace").splitlines())
            max_lines = max(max_lines, lines)
            if lines > line_limit:
                oversized.append((path.relative_to(project.root).as_posix(), lines))

    metrics = {
        "app_files": len(app_files),
        "app_methods": app_methods,
        "session_methods": session_methods,
        "app_invalidates": app_invalidates,
        "app_llm_calls": app_llm_calls,
        "app_store_calls": app_store_calls,
        "app_backrefs": app_backrefs,
        "session_app_params": session_app_params,
        "app_business_core_imports": len(app_core_imports),
        "app_internal_imports": len(app_internal_imports),
        "engine_reexport_aliases": engine_reexport_aliases,
        "view_func_props": view_func_props,
        "test_time_sleep": test_time_sleep,
        "test_context_background": test_context_background,
        "max_file_lines": max_lines,
    }
    return metrics, reactive, oversized


def evaluate(project: Project) -> ArchReport:
    """Evaluate architecture boundaries and ratchet ceilings."""
    budget = load_budget(project)
    boundary_errors = check_boundaries(project)
    metrics, reactive, oversized = measure(project)

    ratchet_errors: list[str] = []
    improvements: list[str] = []
    for key, ceiling in budget.items():
        current = metrics.get(key)
        if current is None:
            continue
        if current > ceiling:
            ratchet_errors.append(
                f"{key}: {current} exceeds ratchet ceiling {ceiling} (+{current - ceiling})"
            )
        elif key != "max_file_lines" and current < ceiling:
            improvements.append(f"{key}: {ceiling} -> {current} (-{ceiling - current})")

    return ArchReport(
        metrics=metrics,
        reactive=reactive,
        boundary_errors=tuple(boundary_errors),
        ratchet_errors=tuple(ratchet_errors),
        improvements=tuple(improvements),
        oversized=tuple(oversized),
    )


def tighten_budget(project: Project) -> list[str]:
    """Lower ratchet ceilings to match improved metrics (never raises ceilings)."""
    budget = load_budget(project)
    metrics, _, _ = measure(project)
    changes: list[str] = []
    for key, ceiling in list(budget.items()):
        if key == "max_file_lines":
            continue
        current = metrics.get(key)
        if current is not None and current < ceiling:
            budget[key] = current
            changes.append(f"{key}: {ceiling} -> {current}")
    if changes:
        save_budget(project, budget)
    return changes


def format_report(report: ArchReport) -> str:
    """Format an architecture check report for CLI output."""
    lines: list[str] = []
    if report.boundary_errors:
        lines.append("boundary violations:")
        lines.extend(f"  {err}" for err in report.boundary_errors)
    if report.ratchet_errors:
        lines.append("ratchet regressions:")
        lines.extend(f"  {err}" for err in report.ratchet_errors)
    if report.oversized:
        lines.append("oversized production files:")
        lines.extend(f"  {path}: {count} lines" for path, count in report.oversized)
    hygiene = [
        f"{key}={report.metrics[key]}"
        for key in ("test_time_sleep", "test_context_background")
        if key in report.metrics
    ]
    if hygiene:
        lines.append("test hygiene: " + ", ".join(hygiene))
    if report.improvements:
        lines.append("ratchet improvements (run 'task arch-tighten' to lock in):")
        lines.extend(f"  {item}" for item in report.improvements)
    return "\n".join(lines)


def run(project: Project, *, tighten: bool = False, verbose: bool = False) -> int:
    """CLI entrypoint for `frthink arch`."""
    if tighten:
        changes = tighten_budget(project)
        if not changes:
            print("arch budget already tight")
            return 0
        print("tightened arch budget:")
        for change in changes:
            print(f"  {change}")
        return 0

    report = evaluate(project)
    if verbose or not report.passed:
        summary = ", ".join(f"{k}={v}" for k, v in report.metrics.items())
        reactive = ", ".join(f"{k}={v}" for k, v in report.reactive.items())
        print(f"metrics:  {summary}")
        print(f"reactive: {reactive}")
    body = format_report(report)
    if body:
        print(body)
    if not report.passed:
        return 1
    print("arch gate passed")
    return 0
