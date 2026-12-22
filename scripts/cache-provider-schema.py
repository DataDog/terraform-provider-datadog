#!/usr/bin/env python3
"""Print the path to a cached Terraform provider schema for make docs."""

import hashlib
import json
import os
import platform
import re
import shlex
import subprocess
import sys
import tempfile
from pathlib import Path


PROVIDER = "registry.terraform.io/hashicorp/datadog"
SOURCE_FIELDS = (
    "GoFiles",
    "CgoFiles",
    "CFiles",
    "CXXFiles",
    "MFiles",
    "HFiles",
    "FFiles",
    "SFiles",
    "SwigFiles",
    "SwigCXXFiles",
    "SysoFiles",
    "EmbedFiles",
)


def output(*args):
    return subprocess.check_output(args, text=True)


def cache_key(terraform):
    go_env = json.loads(
        output(
            "go",
            "env",
            "-json",
            "GOVERSION",
            "GOOS",
            "GOARCH",
            "GO386",
            "GOAMD64",
            "GOARM",
            "GOARM64",
            "CGO_ENABLED",
            "GOEXPERIMENT",
            "GOFIPS140",
            "GOFLAGS",
            "GOHOSTOS",
            "GOHOSTARCH",
            "GOMOD",
            "GOWORK",
            "CC",
            "CXX",
            "CGO_CFLAGS",
            "CGO_CPPFLAGS",
            "CGO_CXXFLAGS",
            "CGO_FFLAGS",
            "CGO_LDFLAGS",
        )
    )
    root = Path.cwd()
    goflags = go_env.pop("GOFLAGS")
    go_platform = f"{go_env['GOOS']}_{go_env['GOARCH']}"
    # Workspaces, vendor trees, and flags that redirect build inputs can resolve code
    # outside the module and its checksums. Leave those builds to tfplugindocs.
    module_file = go_env.pop("GOMOD")
    if (
        Path(module_file) != root / "go.mod"
        or go_env.pop("GOWORK") not in ("", "off")
        or (root / "vendor").exists()
        or any(not re.fullmatch(r"-p=[1-9][0-9]*", flag) for flag in goflags.split())
        or go_platform != f"{go_env['GOHOSTOS']}_{go_env['GOHOSTARCH']}"
        or go_platform != terraform["platform"]
    ):
        return None

    compiler = ""
    if go_env["CGO_ENABLED"] == "1":
        if go_env["CGO_CPPFLAGS"] or any(
            go_env[name] != "-O2 -g"
            for name in ("CGO_CFLAGS", "CGO_CXXFLAGS", "CGO_FFLAGS", "CGO_LDFLAGS")
        ):
            return None
        compiler = output(*shlex.split(go_env["CC"]), "--version")

    fields = ",".join(
        ("Dir", "Module", "Standard", "CgoPkgConfig", "CgoLDFLAGS", *SOURCE_FIELDS)
    )
    packages = output("go", "list", "-mod=readonly", "-deps", f"-json={fields}", ".")
    sources = {"go.mod"}
    sources.update(
        name for name in ("go.sum", "default.pgo") if (root / name).is_file()
    )
    decoder = json.JSONDecoder()
    index = 0
    while index < len(packages):
        if packages[index].isspace():
            index += 1
            continue
        package, index = decoder.raw_decode(packages, index)
        module = package.get("Module", {})
        replacement = module.get("Replace")
        if (replacement and not replacement.get("Version")) or (
            not package.get("Standard")
            and (package.get("CgoPkgConfig") or package.get("CgoLDFLAGS"))
        ):
            return None
        if module.get("Main"):
            directory = Path(package["Dir"]).relative_to(root)
            for field in SOURCE_FIELDS:
                sources.update(str(directory / name) for name in package.get(field, ()))

    inputs = {
        "go": go_env,
        "terraform": terraform["terraform_version"],
        "platform": terraform["platform"],
        "kernel": platform.release(),
        "c_compiler": compiler,
        "runner_image": os.environ.get("ImageVersion", ""),
        "script": hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
        "sources": {
            name: hashlib.sha256((root / name).read_bytes()).hexdigest()
            for name in sorted(sources)
        },
    }
    return hashlib.sha256(json.dumps(inputs, sort_keys=True).encode()).hexdigest()


def valid_schema(path):
    try:
        schema = json.loads(path.read_bytes())
        return isinstance(
            schema["provider_schemas"][PROVIDER]["provider"]["block"], dict
        )
    except (OSError, ValueError, KeyError, TypeError):
        return False


def build_schema(path, platform):
    with tempfile.TemporaryDirectory(prefix="provider-schema-") as workdir:
        workspace = Path(workdir)
        binary = (
            workspace
            / "plugins"
            / PROVIDER
            / "0.0.1"
            / platform
            / "terraform-provider-datadog"
        )
        if platform.startswith("windows_"):
            binary = binary.with_suffix(".exe")
        binary.parent.mkdir(parents=True)
        subprocess.run(
            ["go", "build", "-mod=readonly", "-buildvcs=false", "-o", str(binary), "."],
            check=True,
        )
        (workspace / "provider.tf").write_text('provider "datadog" {}\n')
        # Use the local build even when the caller has custom Terraform CLI settings.
        config = workspace / "terraform.rc"
        config.touch()
        env = {
            name: value
            for name, value in os.environ.items()
            if not name.startswith("TF_")
        }
        env["TF_CLI_CONFIG_FILE"] = str(config)
        subprocess.run(
            [
                "terraform",
                "init",
                "-no-color",
                "-input=false",
                "-get=false",
                "-plugin-dir=./plugins",
            ],
            cwd=workspace,
            env=env,
            stdout=sys.stderr,
            check=True,
        )
        pending = tempfile.NamedTemporaryFile(dir=path.parent, delete=False)
        temporary = Path(pending.name)
        try:
            with pending:
                subprocess.run(
                    ["terraform", "providers", "schema", "-json"],
                    cwd=workspace,
                    env=env,
                    stdout=pending,
                    check=True,
                )
            if not valid_schema(temporary):
                raise ValueError("Terraform did not return the Datadog provider schema")
            temporary.replace(path)
        finally:
            temporary.unlink(missing_ok=True)


def main():
    terraform = json.loads(output("terraform", "version", "-json"))
    key = cache_key(terraform)
    if key is None:
        print(
            "Provider schema cache unavailable for this Go build configuration",
            file=sys.stderr,
        )
        return
    directory = Path(sys.argv[1]).resolve()
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / f"{key}.json"
    if valid_schema(path):
        print("Reusing cached Terraform provider schema", file=sys.stderr)
    else:
        print("Building Terraform provider schema for the cache", file=sys.stderr)
        build_schema(path, terraform["platform"])
    print(path)


if __name__ == "__main__":
    main()
