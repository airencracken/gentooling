"""Optional match adapter for locally installed Gentoo package managers."""
import argparse
import json
import sys


def matcher(name):
	if name == "portage":
		from portage.dep import Atom, match_from_list
		from portage.exception import InvalidAtom as Rejected

		def matches(api, query, candidate):
			return bool(match_from_list(Atom(query, eapi=api), [candidate]))
	else:
		from pkgcore.ebuild.atom import atom
		from pkgcore.ebuild.cpv import VersionedCPV
		from pkgcore.ebuild.errors import MalformedAtom as Rejected

		def matches(api, query, candidate):
			return atom(query, eapi=api).match(VersionedCPV(candidate))
	return matches, Rejected


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("manager", choices=("portage", "pkgcore"))
	matches, rejected = matcher(parser.parse_args().manager)
	for line in sys.stdin:
		case = json.loads(line)
		if case["op"] != "match":
			raise ValueError("use pmscheck -op match")
		query, version = case["args"]
		try:
			result = matches(case["eapi"], query, "cat/pkg-" + version)
			got = "true" if result else "false"
		except rejected:
			got = "rejected"
		print(json.dumps({"id": case["id"], "got": got}))


if __name__ == "__main__":
	main()
