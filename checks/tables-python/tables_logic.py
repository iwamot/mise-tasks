"""What is wrong with how the pure functions of a repository are tested."""

import ast
from collections.abc import Collection
from itertools import takewhile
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


def module_of(test: str, logic: Collection[str]) -> str | None:
    """The module that a file of tests is named after, of those in logic.

    test_a_logic.py and a_logic_test.py are of a_logic.py or _a_logic.py, and so
    is test_a_logic_more.py. Of modules with one name, it is the one in
    directories named as those of the test are, and then the one least deep.
    """
    path = PurePosixPath(test)
    name = path.stem.removeprefix("test_").removesuffix("_test")
    stems = {each: PurePosixPath(each).stem.lstrip("_") for each in logic}
    named = [
        each
        for each, stem in stems.items()
        if name == stem or name.startswith(f"{stem}_")
    ]
    return max(
        named,
        key=lambda each: (
            len(stems[each]),
            shared_directories(test, each),
            -len(PurePosixPath(each).parts),
        ),
        default=None,
    )


def shared_directories(one: str, other: str) -> int:
    """How many directories right above two files have the same names."""
    pairs = zip(
        reversed(PurePosixPath(one).parent.parts),
        reversed(PurePosixPath(other).parent.parts),
        strict=False,
    )
    return len(list(takewhile(lambda pair: pair[0] == pair[1], pairs)))


def is_declared_only(function: ast.FunctionDef | ast.AsyncFunctionDef) -> bool:
    """Whether a function has no code, as those of a Protocol have none."""
    return all(
        isinstance(statement, ast.Expr) and isinstance(statement.value, ast.Constant)
        for statement in function.body
    )


def pure_functions(tree: ast.Module) -> dict[str, int]:
    """The functions at the top of a module and of its classes, with their lines."""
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
        if isinstance(each, FUNCTIONS)
        and not each.name.startswith("__")
        and not is_declared_only(each)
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


def problems_in(path: str, tree: ast.Module, module: str | None) -> list[str]:
    """What is wrong in a file of tests, which is named after a module."""
    if "e2e" in PurePosixPath(path).stem:
        return []
    if module is None:
        return [f"{path}: is named after no *_logic.py and is no e2e test"]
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
    modules = {path: module_of(path, logic) for path in tests}
    used = {
        (modules[path], name)
        for path, tree in tests.items()
        if "e2e" not in PurePosixPath(path).stem
        for name in names_used(tree)
    }
    return [
        *(
            each
            for path, tree in tests.items()
            for each in problems_in(path, tree, modules[path])
        ),
        *(
            f"{path}:{line}: {name} has no table"
            for path, text in logic.items()
            for name, line in pure_functions(ast.parse(text)).items()
            if (path, name) not in used
        ),
    ]
