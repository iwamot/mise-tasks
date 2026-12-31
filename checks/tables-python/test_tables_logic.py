import ast

import pytest
from tables_logic import (
    findings,
    is_declared_only,
    is_logic,
    is_test,
    module_of,
    names_in,
    names_used,
    problem_of,
    problems_in,
    pure_functions,
    renamed_by,
    shared_directories,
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
    ("test", "logic", "expected"),
    [
        (
            "tests/test_a_logic.py",
            ["src/a_logic.py", "src/b_logic.py"],
            "src/a_logic.py",
        ),
        ("tests/a_logic_test.py", ["src/a_logic.py"], "src/a_logic.py"),
        ("tests/test_a_logic.py", ["src/_a_logic.py"], "src/_a_logic.py"),
        ("tests/test_a_logic_more.py", ["src/a_logic.py"], "src/a_logic.py"),
        (
            "tests/test_a_logic_b_logic.py",
            ["a_logic.py", "a_logic_b_logic.py"],
            "a_logic_b_logic.py",
        ),
        # The name of another module, in part.
        ("tests/test_big_a_logic.py", ["src/a_logic.py"], None),
        ("tests/test_a_logical.py", ["src/a_logic.py"], None),
        ("tests/test_a.py", ["src/a_logic.py"], None),
        # Two modules of one name.
        (
            "tests/x/test_a_logic.py",
            ["src/a_logic.py", "src/x/a_logic.py"],
            "src/x/a_logic.py",
        ),
        (
            "tests/test_a_logic.py",
            ["src/x/a_logic.py", "src/a_logic.py"],
            "src/a_logic.py",
        ),
        ("tests/test_a_logic.py", [], None),
    ],
)
def test_module_of(test: str, logic: list[str], expected: str | None):
    assert module_of(test, logic) == expected


@pytest.mark.parametrize(
    ("one", "other", "expected"),
    [
        ("a/b/c.py", "d/b/e.py", 1),
        ("a/b/c.py", "a/b/e.py", 2),
        ("a/b/c.py", "a/d/e.py", 0),
        ("b/c.py", "a/b/e.py", 1),
        ("c.py", "e.py", 0),
    ],
)
def test_shared_directories(one: str, other: str, expected: int):
    assert shared_directories(one, other) == expected


@pytest.mark.parametrize(
    ("function", "expected"),
    [
        (ast.parse("def f(): ...").body[0], True),
        (ast.parse('def f():\n    "Does."').body[0], True),
        (ast.parse('def f():\n    "Does."\n    ...').body[0], True),
        (ast.parse("async def f(): ...").body[0], True),
        (ast.parse('def f():\n    "Does."\n    return 1').body[0], False),
        (ast.parse("def f(): g()").body[0], False),
    ],
)
def test_is_declared_only(function: ast.FunctionDef, expected: bool):
    assert is_declared_only(function) == expected


@pytest.mark.parametrize(
    ("tree", "expected"),
    [
        (ast.parse("def f(): return 1\n\nasync def g(): return 1\n"), {"f": 1, "g": 3}),
        # One within another is part of it.
        (ast.parse("def f():\n    def g(): return 1\n"), {"f": 1}),
        (
            ast.parse(
                "class A:\n"
                "    def __init__(self): ...\n"
                "    def f(self): ...\n"
                "    def g(self): return 1\n"
            ),
            {"g": 4},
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
    ("path", "tree", "module", "expected"),
    [
        ("test_a_logic.py", ast.parse(TESTED), "a_logic.py", []),
        (
            "test_a_logic.py",
            ast.parse("def h(): ...\ndef test_f(): ...\n"),
            "a_logic.py",
            ["test_a_logic.py:2: test_f has no table"],
        ),
        ("test_a_e2e.py", ast.parse("def test_f(): ...\n"), None, []),
        (
            "tests/test_a.py",
            ast.parse(TESTED),
            None,
            ["tests/test_a.py: is named after no *_logic.py and is no e2e test"],
        ),
    ],
)
def test_problems_in(
    path: str, tree: ast.Module, module: str | None, expected: list[str]
):
    assert problems_in(path, tree, module) == expected


@pytest.mark.parametrize(
    ("texts", "expected"),
    [
        ({"a_logic.py": "def f(a): return a\n", "test_a_logic.py": TESTED}, []),
        (
            {
                "a_logic.py": "def f(a): return a\ndef g(): return 1\n",
                "test_a_logic.py": TESTED,
            },
            ["a_logic.py:2: g has no table"],
        ),
        # The table of a function is none of one with its name elsewhere.
        (
            {
                "a_logic.py": "def f(a): return a\n",
                "b_logic.py": "def f(a): return a\n",
                "test_a_logic.py": TESTED,
            },
            ["b_logic.py:1: f has no table"],
        ),
        # An end-to-end test is no table of what it names.
        (
            {"a_logic.py": "def f(a): return a\n", "test_a_logic_e2e.py": TESTED},
            ["a_logic.py:1: f has no table"],
        ),
        (
            {"a_logic.py": "", "test_a_logic.py": "def test_f(): ...\n"},
            ["test_a_logic.py:1: test_f has no table"],
        ),
        ({"a.py": "def f(): return 1\n"}, ["found no *_logic.py"]),
        ({}, ["found no *_logic.py"]),
    ],
)
def test_findings(texts: dict[str, str], expected: list[str]):
    assert findings(texts) == expected
