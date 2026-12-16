"""Optional dependency adapter for locally installed Gentoo libraries."""
import argparse
import json
import sys
from types import SimpleNamespace


def portage_match(api, op, args):
	from portage.dep import Atom, match_from_list

	query = Atom(args[0], eapi=api)
	if op == "source-atom":
		return True
	if op == "match":
		return bool(match_from_list(query, ["cat/pkg-" + args[1]]))

	from portage.versions import _pkg_str

	candidate = _pkg_str("cat/pkg-1", slot=args[1] if op == "slot-match" else "0", eapi=api)
	if op == "use-match":
		from _emerge.Package import Package

		iuse = Package._iuse(candidate, args[1].split(), lambda flag: False, api)
		object.__setattr__(candidate, "iuse", iuse)
		object.__setattr__(candidate, "use", SimpleNamespace(enabled=frozenset(args[2].split())))
		query = query.evaluate_conditionals(frozenset(args[3].split()))
	return bool(match_from_list(query, [candidate]))


def pkgcore_match(api, op, args):
	from pkgcore.ebuild.atom import atom
	from pkgcore.ebuild.cpv import VersionedCPV

	query = atom(args[0], eapi=api)
	if op == "source-atom":
		return True
	if op == "match":
		return query.match(VersionedCPV("cat/pkg-" + args[1]))

	from pkgcore.ebuild.eapi import get_eapi
	from pkgcore.ebuild.ebuild_src import package
	from pkgcore.package.mutated import MutatedPkg

	# Let pkgcore calculate IUSE, slot and implicit subslot from metadata.
	pkg = package(None, None, "cat", "pkg", "1")
	object.__setattr__(pkg, "eapi", get_eapi(api))
	data = {"SLOT": args[1] if op == "slot-match" else "0"}
	enabled = frozenset()
	if op == "use-match":
		data["IUSE"] = args[1]
		enabled = frozenset(args[2].split())
		evaluated = []
		query.evaluate_conditionals(None, evaluated, frozenset(args[3].split()))
		(query,) = evaluated
	object.__setattr__(pkg, "data", data)
	candidate = MutatedPkg(pkg, {"use": enabled})
	return query.match(candidate)


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("manager", choices=("portage", "pkgcore"))
	if parser.parse_args().manager == "portage":
		from portage.exception import InvalidAtom as rejected
		match = portage_match
	else:
		from pkgcore.ebuild.errors import MalformedAtom as rejected
		match = pkgcore_match
	for line in sys.stdin:
		case = json.loads(line)
		op = case["op"]
		if op not in ("match", "source-atom", "slot-match", "use-match"):
			raise ValueError("select match, source-atom, slot-match or use-match with -op")
		try:
			result = match(case["eapi"], op, case["args"])
			got = "true" if result else "false"
		except rejected:
			got = "false" if op == "source-atom" else "rejected"
		print(json.dumps({"id": case["id"], "got": got}))


if __name__ == "__main__":
	main()
