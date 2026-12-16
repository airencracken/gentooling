"""Compare physical headers via native readers. No ebuild is sourced."""
import argparse
import json
from pathlib import Path
import sys
import tempfile


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("manager", choices=("portage", "pkgcore"))
	manager = parser.parse_args().manager
	with tempfile.TemporaryDirectory() as work:
		root = Path(work)
		if manager == "portage":
			import portage
			print("Portage", portage.VERSION, file=sys.stderr)

			def observe(path):
				with path.open(encoding="utf-8") as stream:
					return portage._parse_eapi_ebuild_head(stream)[0] or "0"
		else:
			import pkgcore
			from pkgcore.ebuild.repository import UnconfiguredTree
			from pkgcore.package.errors import MetadataException
			print("pkgcore", pkgcore.__version__, file=sys.stderr)
			(root / "profiles").mkdir()
			(root / "profiles/repo_name").write_text("fixture\n")
			(root / "profiles/categories").write_text("cat\n")
			(root / "metadata").mkdir()
			(root / "metadata/layout.conf").write_text("masters =\n")
			tree = UnconfiguredTree(work, package_cache=False)

			def observe(path):
				pkg = tree.package_class("cat", "pkg", "1")
				try:
					return str(pkg.eapi)
				except MetadataException:
					return "rejected"

		path = root / "cat/pkg/pkg-1.ebuild"
		path.parent.mkdir(parents=True)
		for line in sys.stdin:
			case = json.loads(line)
			if case["op"] != "eapi-header":
				raise ValueError("select -op eapi-header")
			source, = case["args"]
			path.write_bytes(source.encode("utf-8"))
			print(json.dumps({"id": case["id"], "got": observe(path)}))


if __name__ == "__main__":
	main()
