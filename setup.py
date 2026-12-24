"""Build a local platform wheel with the native tmus command."""
import subprocess
import sys
from pathlib import Path

from setuptools import setup
from setuptools.command.bdist_wheel import bdist_wheel
from distutils.command.build_scripts import build_scripts


class GoScripts(build_scripts):
    def run(self):
        if sys.platform != "linux":
            raise RuntimeError("tmus requires Linux and libmpv")
        output = Path(self.build_dir) / "tmus"
        output.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(
            ["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
             "-o", str(output), "."],
            check=True,
        )


class NativeWheel(bdist_wheel):
    def finalize_options(self):
        super().finalize_options()
        self.root_is_pure = False

    def get_tag(self):
        return "py3", "none", super().get_tag()[2]


setup(scripts=["main.go"], cmdclass={"build_scripts": GoScripts, "bdist_wheel": NativeWheel})
