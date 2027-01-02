def add(left, right):
    return left + right


def build_info():
    try:
        from ._build_info_generated import BUILD_INFO
    except ModuleNotFoundError as error:
        if error.name != f"{__name__}._build_info_generated":
            raise
        return {
            "version": "dev",
            "commit": None,
            "date": None,
            "target": {"model": "unknown", "os": None, "arch": None, "runtime": None},
        }
    return BUILD_INFO
