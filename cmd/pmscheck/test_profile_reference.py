from pathlib import Path
import tempfile
import unittest

from profile_reference import fixture


class FixtureTest(unittest.TestCase):
	def test_profiles(self):
		with tempfile.TemporaryDirectory() as root:
			leaf = fixture(Path(root), "8", ["tokens", "USE", "USE=a b", "USE=-a c"])
			self.assertEqual((leaf / "parent").read_text(), "../layer0\n")
			self.assertEqual((leaf / "make.defaults").read_text(), 'USE="-a c"\nOBSERVED="$USE"\n')
			self.assertEqual((leaf.parent / "layer0/make.defaults").read_text(), 'ARCH="amd64"\nUSE="a b"\n')
			self.assertEqual((Path(root) / "etc/portage/make.profile").resolve(), leaf)

	def test_rejects_unexpected_syntax(self):
		for layer in ("USE", "A=one\nB=two", 'X="bar"', "USE=$(id)", "=a"):
			with self.subTest(layer=layer), tempfile.TemporaryDirectory() as root, self.assertRaises(ValueError):
				fixture(Path(root), "9", ["tokens", "USE", layer])
