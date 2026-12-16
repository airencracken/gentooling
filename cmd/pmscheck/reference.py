"""Optional dependency adapter for locally installed Gentoo libraries."""
import argparse
import json
import sys
from types import SimpleNamespace


def portage_match(api, op, args):
	from portage.dep import Atom, match_from_list

	if op == "required-use":
		from portage.dep import check_required_use

		flags = set(args[1].split())
		return bool(check_required_use(args[0], set(args[2].split()), flags.__contains__, eapi=api))
	if op == "license-files":
		from portage.dep import use_reduce

		tokens = use_reduce(args[0], matchall=True, flat=True, eapi=api)
		return set(tokens).difference({"||"}).issubset(args[2].split())
	if op == "license-match":
		from portage.package.ebuild._config.LicenseManager import LicenseManager

		manager = LicenseManager(SimpleNamespace(profile_locations=[]), user_config=False)
		manager.set_accept_license_str("-* " + args[3])
		return not manager.getMissingLicenses("cat/pkg-1", args[2], args[0], "0", "test")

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


def pkgcore_package(api, data):
	from pkgcore.ebuild.eapi import get_eapi
	from pkgcore.ebuild.ebuild_src import package

	pkg = package(None, None, "cat", "pkg", "1")
	object.__setattr__(pkg, "eapi", get_eapi(api))
	object.__setattr__(pkg, "data", data)
	return pkg


def pkgcore_match(api, op, args):
	from pkgcore.ebuild.atom import atom
	from pkgcore.ebuild.cpv import VersionedCPV

	if op == "required-use":
		pkg = pkgcore_package(api, {"IUSE": args[1], "REQUIRED_USE": args[0]})
		flags = set(args[2].split())
		return all(rule.match(flags) for rule in pkg.required_use.evaluate_depset(flags))
	if op == "license-files":
		pkg = pkgcore_package(api, {"IUSE": args[1], "LICENSE": args[0]})
		nodes = pkg.license.find_cond_nodes(pkg.license, yield_non_conditionals=True)
		return {name for name, conditions in nodes}.issubset(args[2].split())
	if op == "license-match":
		from pkgcore.ebuild.domain import domain

		pkg = pkgcore_package(api, {"IUSE": args[1], "LICENSE": args[0]})
		licenses = pkg.license.evaluate_depset(set(args[2].split()))
		policy = SimpleNamespace(pkg_licenses=[], _default_licenses_manager=SimpleNamespace(groups={}))
		candidate = SimpleNamespace(license=licenses, repo=None)
		return domain._apply_license_filter(policy, ["-*", *args[3].split()], candidate, "match")

	query = atom(args[0], eapi=api)
	if op == "source-atom":
		return True
	if op == "match":
		return query.match(VersionedCPV("cat/pkg-" + args[1]))

	from pkgcore.package.mutated import MutatedPkg

	# Let pkgcore calculate IUSE, slot and implicit subslot from metadata.
	data = {"SLOT": args[1] if op == "slot-match" else "0"}
	enabled = frozenset()
	if op == "use-match":
		data["IUSE"] = args[1]
		enabled = frozenset(args[2].split())
		evaluated = []
		query.evaluate_conditionals(None, evaluated, frozenset(args[3].split()))
		(query,) = evaluated
	candidate = MutatedPkg(pkgcore_package(api, data), {"use": enabled})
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
		if op not in ("match", "source-atom", "slot-match", "use-match", "required-use", "license-match", "license-files"):
			raise ValueError("select match, source-atom, slot-match, use-match, required-use, license-match or license-files with -op")
		try:
			result = match(case["eapi"], op, case["args"])
			got = "true" if result else "false"
		except rejected:
			got = "false" if op == "source-atom" else "rejected"
		print(json.dumps({"id": case["id"], "got": got}))


if __name__ == "__main__":
	main()
