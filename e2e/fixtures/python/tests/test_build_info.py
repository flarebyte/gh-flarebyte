from flarebyte_python_fixture import build_info


def test_build_info_contract():
    info = build_info()
    assert set(info) == {"version", "commit", "date", "target"}
    assert info["target"]["model"] in {"unknown", "runtime", "source"}
