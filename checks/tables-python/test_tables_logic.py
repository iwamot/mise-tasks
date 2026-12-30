import ast

import pytest
from tables_logic import (
    findings,
    is_logic,
    is_test,
    names_in,
    names_used,
    problem_of,
    problems_in,
    pure_functions,
    renamed_by,
)

TABLE = '@pytest.mark.parametrize("a", [1])\n'
TESTED = f"{TABLE}def test_f(a):\n    assert f(a) == a\n"


@pytest.mark.parametrize(
    ("path", "expected"),
    [
        ("tests/test_a.py", True),
        ("a_test.py", True),
        ("tests/a.py", False),
        ("test_a/b.py", False),
        ("latest.py", False),
        ("", False),
    ],
)
def test_is_test(path: str, expected: bool):
    assert is_test(path) == expected


@pytest.mark.parametrize(
    ("path", "expected"),
    [
        ("src/a_logic.py", True),
        ("src/a.py", False),
        ("tests/test_a_logic.py", False),
        ("a_logic/b.py", False),
        ("", False),
    ],
)
def test_is_logic(path: str, expected: bool):
    assert is_logic(path) == expected


@pytest.mark.parametrize(
    ("tree", "expected"),
    [
        (ast.parse("def f(): ...\n\nasync def g(): ...\n"), {"f": 1, "g": 3}),
        # One within another is part of it.
        (ast.parse("def f():\n    def g(): ...\n"), {"f": 1}),
        (
            ast.parse(
                "class A:\n"
                "    def __init__(self): ...\n"
                "    def f(self): ...\n"
                "    def visit_Name(self, node): ...\n"
            ),
            {"f": 3},
        ),
        (ast.parse("x = 1\n"), {}),
        (ast.parse(""), {}),
    ],
)
def test_pure_functions(tree: ast.Module, expected: dict[str, int]):
    assert pure_functions(tree) == expected


@pytest.mark.parametrize(
    ("node", "expected"),
    [
        (ast.parse("a.b(c)[d]"), {"a", "b", "c", "d"}),
        (ast.parse("def f(a): return 1"), set()),
        (ast.parse("'a'"), set()),
    ],
)
def test_names_in(node: ast.AST, expected: set[str]):
    assert names_in(node) == expected


@pytest.mark.parametrize(
    ("tree", "expected"),
    [
        (ast.parse("def test_f(): f(1)\n"), {"test_f", "f"}),
        (ast.parse("def test_f(): m.f(1)\n"), {"test_f", "m", "f"}),
        # By a helper, though not by one that no test calls.
        (
            ast.parse("def h(): f()\ndef i(): g()\ndef test_f(): h()\n"),
            {"test_f", "h", "f"},
        ),
        (ast.parse("def h(): h()\ndef test_f(): h()\n"), {"test_f", "h"}),
        (
            ast.parse("from m import f as g\ndef test_f(): g()\n"),
            {"test_f", "f"},
        ),
        # An import alone tests nothing.
        (ast.parse("from m import f\n"), set()),
    ],
)
def test_names_used(tree: ast.Module, expected: set[str]):
    assert names_used(tree) == expected


@pytest.mark.parametrize(
    ("tree", "expected"),
    [
        (
            ast.parse("from m import a as b, c\nfrom n import d as e"),
            {"b": "a", "e": "d"},
        ),
        (ast.parse("import m as n"), {}),
        (ast.parse(""), {}),
    ],
)
def test_renamed_by(tree: ast.Module, expected: dict[str, str]):
    assert renamed_by(tree) == expected


@pytest.mark.parametrize(
    ("test", "expected"),
    [
        (ast.parse(TESTED).body[0], None),
        (ast.parse("def test_f():\n    assert f(1) == 1\n").body[0], "has no table"),
        (
            ast.parse("@pytest.mark.slow\ndef test_f(): ...\n").body[0],
            "has no table",
        ),
        (
            ast.parse(f"{TABLE}def test_f(a):\n    assert f(a) == a + 1\n").body[0],
            "computes in its body: a + 1",
        ),
        (
            ast.parse(f"{TABLE}def test_f(a):\n    assert f([a]) == a\n").body[0],
            "computes in its body: [a]",
        ),
    ],
)
def test_problem_of(test: ast.FunctionDef, expected: str | None):
    assert problem_of(test) == expected


@pytest.mark.parametrize(
    ("path", "tree", "expected"),
    [
        ("test_a_logic.py", ast.parse(TESTED), []),
        (
            "test_a_logic.py",
            ast.parse("def h(): ...\ndef test_f(): ...\n"),
            ["test_a_logic.py:2: test_f has no table"],
        ),
        ("test_a_e2e.py", ast.parse("def test_f(): ...\n"), []),
        (
            "tests/test_a.py",
            ast.parse(TESTED),
            ["tests/test_a.py: is no test of a *_logic.py and no e2e test"],
        ),
    ],
)
def test_problems_in(path: str, tree: ast.Module, expected: list[str]):
    assert problems_in(path, tree) == expected


@pytest.mark.parametrize(
    ("texts", "expected"),
    [
        ({"a_logic.py": "def f(a): ...\n", "test_a_logic.py": TESTED}, []),
        (
            {"a_logic.py": "def f(a): ...\ndef g(): ...\n", "test_a_logic.py": TESTED},
            ["a_logic.py:2: g has no table"],
        ),
        # An end-to-end test is no table of what it names.
        (
            {"a_logic.py": "def f(a): ...\n", "test_e2e.py": TESTED},
            ["a_logic.py:1: f has no table"],
        ),
        (
            {"a_logic.py": "", "test_a_logic.py": "def test_f(): ...\n"},
            ["test_a_logic.py:1: test_f has no table"],
        ),
        ({"a.py": "def f(): ...\n"}, ["found no *_logic.py"]),
        ({}, ["found no *_logic.py"]),
    ],
)
def test_findings(texts: dict[str, str], expected: list[str]):
    assert findings(texts) == expected
