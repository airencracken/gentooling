"""Optional integration checks using the installed Portage and pkgcore libraries."""
import tempfile
import unittest
from pathlib import Path

from license_inventory import cases, expressions
from reference import pkgcore_match, portage_match


class InventoryTest(unittest.TestCase):
	def test_capture_and_compare(self):
		with tempfile.TemporaryDirectory() as root:
			cache = Path(root)
			with self.assertRaises(ValueError):
				expressions([cache])
			category = cache / "cat"
			category.mkdir()
			raw = "|| ( MIT !foo? ( BSD ISC ) ) MIT"
			for name, api in (("a", "8"), ("b", "8"), ("c", "9"), ("d", "6")):
				(category / name).write_text(f"EAPI={api}\nLICENSE={raw}\n")
			rows = list(cases(expressions([cache])))
		self.assertEqual([row["id"] for row in rows], list(range(1, 9)))
		self.assertEqual([row["eapi"] for row in rows], ["8"] * 4 + ["9"] * 4)
		self.assertEqual([row["args"][2] for row in rows[:4]], ["BSD ISC MIT", "ISC MIT", "BSD MIT", "BSD ISC"])
		for i, row in enumerate(rows):
			self.assertEqual(row["args"][:2], [raw, "foo"])
			self.assertEqual(row["want"], "true" if i % 4 == 0 else "false")
			for match in (portage_match, pkgcore_match):
				self.assertEqual(match(row["eapi"], row["op"], row["args"]), i % 4 == 0)


if __name__ == "__main__":
	unittest.main()
