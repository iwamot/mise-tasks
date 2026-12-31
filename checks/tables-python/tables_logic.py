"""What is wrong with how the pure functions of a repository are tested."""

import ast
from pathlib import PurePosixPath

# What puts a value together, or decides on one, where a row should state it.
COMPUTING = (
    ast.BinOp,
    ast.Dict,
    ast.DictComp,
    ast.For,
    ast.GeneratorExp,
    ast.If,
    ast.IfExp,
    ast.JoinedStr,
    ast.List,
    ast.ListComp,
    ast.Set,
    ast.SetComp,
    ast.While,
)

FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)


def is_test(path: str) -> bool:
    name = PurePosixPath(path).name
    return name.startswith("test_") or name.endswith("_test.py")


def is_logic(path: str) -> bool:
    return path.endswith("_logic.py") and not is_test(path)


def pure_functions(tree: ast.Module) -> dict[str, int]:
    """The functions at the top of a module and of its classes, with their lines.

    The visit_ methods of a class are left out: ast calls them, and no test.
    """
    held = [
        *tree.body,
        *(
            each
            for top in tree.body
            if isinstance(top, ast.ClassDef)
            for each in top.body
        ),
    ]
    return {
        each.name: each.lineno
        for each in held
        if isinstance(each, FUNCTIONS) and not each.name.startswith(("__", "visit_"))
    }


def names_in(node: ast.AST) -> set[str]:
    """The names in a part of a program, those of attributes included."""
    return {
        each.id if isinstance(each, ast.Name) else each.attr
        for each in ast.walk(node)
        if isinstance(each, ast.Name | ast.Attribute)
    }


def names_used(tree: ast.Module) -> set[str]:
    """What the tests of a file name, themselves or in a helper beside them.

    The names are those that the functions have in their own modules.
    """
    functions = {
        each.name: each for each in ast.walk(tree) if isinstance(each, FUNCTIONS)
    }
    used: set[str] = set()
    waiting = [name for name in functions if name.startswith("test")]
    while waiting:
        name = waiting.pop()
        if name not in used:
            used.add(name)
            if name in functions:
                waiting += names_in(functions[name])
    renamed = renamed_by(tree)
    return {renamed.get(name, name) for name in used}


def renamed_by(tree: ast.Module) -> dict[str, str]:
    """What a file imports under another name: the names there, by those here."""
    return {
        each.asname: each.name
        for node in tree.body
        if isinstance(node, ast.ImportFrom)
        for each in node.names
        if each.asname
    }


def problem_of(test: ast.FunctionDef | ast.AsyncFunctionDef) -> str | None:
    """What keeps a test from being a table test of a pure function."""
    marks = [ast.unparse(mark) for mark in test.decorator_list]
    if not any(mark.startswith("pytest.mark.parametrize(") for mark in marks):
        return "has no table"
    for statement in test.body:
        for node in ast.walk(statement):
            if isinstance(node, COMPUTING):
                return f"computes in its body: {ast.unparse(node)}"
    return None


def problems_in(path: str, tree: ast.Module) -> list[str]:
    """What is wrong in a file of tests."""
    stem = PurePosixPath(path).stem
    if "e2e" in stem:
        return []
    if "_logic" not in stem:
        return [f"{path}: is no test of a *_logic.py and no e2e test"]
    problems = {
        node: problem_of(node)
        for node in ast.walk(tree)
        if isinstance(node, FUNCTIONS) and node.name.startswith("test")
    }
    return [
        f"{path}:{node.lineno}: {node.name} {problem}"
        for node, problem in problems.items()
        if problem is not None
    ]


def findings(texts: dict[str, str]) -> list[str]:
    """What is wrong in the Python files of a repository, by path."""
    logic = {path: text for path, text in texts.items() if is_logic(path)}
    if not logic:
        return ["found no *_logic.py"]
    tests = {path: ast.parse(text) for path, text in texts.items() if is_test(path)}
    used = {
        name
        for path, tree in tests.items()
        if "_logic" in PurePosixPath(path).stem
        for name in names_used(tree)
    }
    return [
        *(each for path, tree in tests.items() for each in problems_in(path, tree)),
        *(
            f"{path}:{line}: {name} has no table"
            for path, text in logic.items()
            for name, line in pure_functions(ast.parse(text)).items()
            if name not in used
        ),
    ]
