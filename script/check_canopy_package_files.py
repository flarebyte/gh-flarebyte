"""Check that a package mapped by Directory Canopy contains source files."""

import json
import sys

VERSION = 1


def respond(request):
    command = request["command"]
    response = {"command": command, "version": VERSION}
    if command == "help":
        return dict(
            response,
            description="Check that the mapped package contains source files.",
            fields=[],
        )
    if request["version"] != VERSION:
        return dict(
            response,
            status="invalid",
            issues=[
                {
                    "field": "/version",
                    "code": "version_mismatch",
                    "message": f"Set the package-files script version to {VERSION}.",
                }
            ],
        )
    if command == "validate":
        return dict(response, status="valid")

    check = {"test": "package-files", "action": "pass"}
    if not request["files"]:
        check.update(
            action="fail", message="The package rule selected no Go source files."
        )
    return dict(response, status="completed", checks=[check])


if __name__ == "__main__":
    print(json.dumps(respond(json.load(sys.stdin))))
