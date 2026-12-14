# Test fixtures

`kiosk/` is a small sysdef written for the tests. It uses every construct of the
language once (both layers, a component in its own file and one written inline, an
external component, both forms of actor, every entry kind, nested data fields,
numbered steps with sub-steps, references in each of those places), and unlike the
examples it has requirements in the FSL. Tests assert exact values against it, so
change it together with the tests.
