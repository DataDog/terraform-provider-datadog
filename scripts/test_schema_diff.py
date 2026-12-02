#!/usr/bin/env python3
"""Unit tests for schema_diff.py."""

import json
import os
import tempfile
import unittest

from schema_diff import (
    ADDITIVE,
    BREAKING,
    CHECK,
    DOCS,
    compare,
    escape,
    group,
    main,
    min_level,
    notes_for,
    render,
)

W = "widget.scatterplot_definition"


def field(**attrs):
    base = {"Type": "string", "OmitEmpty": "true", "Description": "aaa"}
    base.update(attrs)
    return {k: v for k, v in base.items() if v is not None}


def levels(base, head):
    return [(c["path"], c["level"]) for c in compare(base, head)]


class TestRules(unittest.TestCase):
    def test_new_optional_field_is_additive(self):
        self.assertEqual(levels({W: {"Type": "widget"}}, {W: {"Type": "widget"}, W + ".palette": field()}),
                         [(W + ".palette", ADDITIVE)])

    def test_new_widget_is_additive_and_hides_its_fields(self):
        head = {"widget.point_plot_definition": {"Type": "widget"},
                "widget.point_plot_definition.title": field(Required="true")}
        self.assertEqual(levels({}, head), [("widget.point_plot_definition", ADDITIVE)])

    def test_required_inside_new_block_is_additive(self):
        base = {W: {"Type": "widget"}}
        head = {W: {"Type": "widget"}, W + ".time": field(Type="block", OmitEmpty=None),
                W + ".time.live": field(Required="true")}
        self.assertEqual(levels(base, head), [(W + ".time", ADDITIVE)])

    def test_new_field_with_zero_value_choices_is_check(self):
        for attrs in ({"Default": "true"}, {"PreserveZero": "true"}, {"OmitEmpty": None}, {"NullOnClear": "true"}):
            with self.subTest(attrs=attrs):
                self.assertEqual(levels({W: {}}, {W: {}, W + ".x": field(**attrs)}), [(W + ".x", CHECK)])

    def test_new_required_field_in_existing_block_is_breaking(self):
        self.assertEqual(levels({W: {}}, {W: {}, W + ".x": field(Required="true")}), [(W + ".x", BREAKING)])

    def test_removed_field_is_breaking(self):
        self.assertEqual(levels({W: {}, W + ".x": field()}, {W: {}}), [(W + ".x", BREAKING)])

    def test_enum_values(self):
        before = field(ValidValues='["a","b"]')
        self.assertEqual(levels({W + ".x": before}, {W + ".x": field(ValidValues='["a","b","c"]')}), [(W + ".x", ADDITIVE)])
        self.assertEqual(levels({W + ".x": before}, {W + ".x": field(ValidValues='["a"]')}), [(W + ".x", BREAKING)])

    def test_changed_attributes(self):
        cases = [
            ({"OmitEmpty": None}, CHECK),
            ({"Deprecated": '"use y"'}, CHECK),
            ({"Required": "true"}, BREAKING),
            ({"Type": "int"}, BREAKING),
            ({"JSONKey": '"xs"'}, BREAKING),
            ({"MaxItems": "1"}, BREAKING),
            ({"ForceNew": "true"}, BREAKING),
            ({"SomethingNew": "true"}, CHECK),
            ({"Description": "bbb"}, DOCS),
        ]
        for attrs, level in cases:
            with self.subTest(attrs=attrs):
                self.assertEqual(levels({W + ".x": field()}, {W + ".x": field(**attrs)}), [(W + ".x", level)])

    def test_required_to_optional_is_check(self):
        self.assertEqual(levels({W + ".x": field(Required="true")}, {W + ".x": field()}), [(W + ".x", CHECK)])


class TestGroupingAndRendering(unittest.TestCase):
    def test_same_change_in_several_widgets_is_shown_once(self):
        base = {"widget.a_definition.request.unit": field(), "widget.b_definition.request.unit": field()}
        head = {k: field(OmitEmpty=None) for k in base}
        grouped = group(compare(base, head))
        self.assertEqual(len(grouped), 1)
        self.assertEqual(grouped[0]["path"], "widget.*.request.unit")
        self.assertEqual(grouped[0]["widgets"], ["a_definition", "b_definition"])

    def test_order_is_breaking_check_additive(self):
        base = {W: {}, W + ".gone": field(), W + ".x": field()}
        head = {W: {}, W + ".x": field(OmitEmpty=None), W + ".new": field()}
        self.assertEqual([c["level"] for c in group(compare(base, head))], [BREAKING, CHECK, ADDITIVE])

    def test_escape(self):
        self.assertEqual(escape('a "b" [c] <d>'), "a #quot;b#quot; #91;c#93; #lt;d#gt;")

    def test_node_limit_drops_the_diagram(self):
        head = {W + ".f%02d" % i: field() for i in range(45)}
        md = render(group(compare({W: {}}, dict(head, **{W: {}}))), [])
        self.assertNotIn("```mermaid", md)
        self.assertIn("only the table is shown", md)

    def test_small_change_has_a_diagram(self):
        md = render(group(compare({W: {}}, {W: {}, W + ".palette": field()})), [], "1a2b3c4d", "5d6e7f80")
        self.assertIn("```mermaid", md)
        self.assertIn("+ palette", md)
        self.assertIn("Base 1a2b3c4, head 5d6e7f8", md)

    def test_engine_change_forces_review(self):
        notes = notes_for(["datadog/dashboardmapping/engine.go"])
        self.assertEqual(len(notes), 1)
        self.assertEqual(min_level([], notes), "needs-review")
        self.assertEqual(min_level([{"level": ADDITIVE}], []), "low")


class TestMain(unittest.TestCase):
    def test_stable_output_and_unreadable_base(self):
        tmp = tempfile.mkdtemp()
        dump = os.path.join(tmp, "dump.json")
        with open(dump, "w") as f:
            json.dump([{"path": W, "attrs": {"Type": "widget"}}], f)
        out_json, out_md = os.path.join(tmp, "d.json"), os.path.join(tmp, "d.md")
        main(["--base", dump, "--head", dump, "--json", out_json, "--markdown", out_md])
        with open(out_md) as f:
            self.assertIn("No schema change.", f.read())
        main(["--base", os.path.join(tmp, "missing.json"), "--head", dump, "--json", out_json, "--markdown", out_md])
        with open(out_json) as f:
            self.assertEqual(json.load(f)["min_level"], "needs-review")


if __name__ == "__main__":
    unittest.main()
