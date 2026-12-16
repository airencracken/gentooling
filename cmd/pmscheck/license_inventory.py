"""Export license-files comparisons from one or more Gentoo md5-cache directories."""
import argparse
import json
from pathlib import Path


def expressions(directories):
	seen = set()
	for directory in directories:
		if not directory.is_dir():
			raise ValueError(f"missing cache directory {directory}")
		for path in directory.glob("*/*"):
			if not path.is_file():
				continue
			fields = dict(line.split("=", 1) for line in path.read_text().splitlines() if "=" in line)
			api = fields.get("EAPI")
			if api in ("7", "8", "9") and fields.get("LICENSE"):
				seen.add((api, fields["LICENSE"]))
	if not seen:
		raise ValueError("no EAPI 7, 8 or 9 LICENSE records found")
	return sorted(seen)


def cases(records):
	from portage.dep import use_reduce

	index = 0
	for api, expr in records:
		# Treat every referenced condition as declared. These comparisons
		# isolate name lookup from profile and IUSE_EFFECTIVE computation.
		flags = sorted({token[:-1].removeprefix("!") for token in expr.split() if token.endswith("?")})
		tokens = use_reduce(expr, matchall=True, flat=True, eapi=api)
		names = sorted(set(tokens).difference({"||"}))
		for missing in [None, *names]:
			available = " ".join(name for name in names if name != missing)
			index += 1
			yield {"id": index, "eapi": api, "section": "7.3", "op": "license-files",
				"args": [expr, " ".join(flags), available], "want": "true" if missing is None else "false"}


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("cache", type=Path, nargs="+")
	for case in cases(expressions(parser.parse_args().cache)):
		print(json.dumps(case))


if __name__ == "__main__":
	main()
