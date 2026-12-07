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
    group,
    main,
    min_level,
    notes_for,
    render,
    spec,
    tree,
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
            ({"Description": "bbb", "Doc": "New text."}, DOCS),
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

    def test_doc_text_is_not_compared(self):
        # A base dumped by older code has no Doc attribute.
        self.assertEqual(compare({W + ".x": field()}, {W + ".x": field(Doc="What x is for.")}), [])
        self.assertNotIn("Doc", spec(field(Doc="What x is for.")))

    def test_tree_shows_existing_fields_and_groups_by_data_source(self):
        q = "widget.list_stream_definition.request.query"
        w = "widget.wildcard_definition.request.liststream_request.query"
        base = {q + ".data_source": field(Doc="Source to query. More text."), w + ".data_source": field()}
        new = {
            "persona": field(Doc="Persona filter for the `issue_stream` data source.", ValidValues='["all","mobile"]'),
            "states": field(Type="string_list", Doc="Filter by issue states. Usable only with `issue_stream`."),
            "version": field(Doc="Version of the query."),
        }
        head = dict(base)
        for block in (q, w):
            head.update({block + "." + k: v for k, v in new.items()})
        text = tree(group(compare(base, head)), head)
        self.assertIn("list_stream_definition › request › query", text)
        self.assertIn("├── data_source", text)
        self.assertIn("Source to query", text)
        self.assertNotIn("More text", text)
        self.assertIn("new: only with `issue_stream`", text)
        self.assertIn("+ persona", text)
        self.assertIn("all | mobile", text)
        self.assertIn("└── + states", text)
        self.assertIn("Same change in: wildcard_definition › request › liststream_request › query", text)
        self.assertEqual(text.count("+ version"), 1)

    def test_tree_flags_check_changes(self):
        text = tree(group(compare({W + ".x": field()}, {W + ".x": field(OmitEmpty=None)})), {W + ".x": field()})
        self.assertIn("~ x", text)
        self.assertIn("⚠ OmitEmpty", text)

    def test_line_limit_drops_the_tree(self):
        # Each widget gets a differently named field, so no two blocks merge.
        blocks = {"widget.w%02d_definition" % i: {} for i in range(40)}
        head = dict(blocks, **{b + ".f%d" % i: field() for i, b in enumerate(blocks)})
        md = render(group(compare(blocks, head)), [], head=head)
        self.assertNotIn("```text", md)
        self.assertIn("only the table is shown", md)

    def test_small_change_has_a_tree(self):
        head = {W: {}, W + ".xaxis": field(Doc="X axis."), W + ".palette": field(Doc="Color palette.")}
        md = render(group(compare({W: {}, W + ".xaxis": field()}, head)), [], "1a2b3c4d", "5d6e7f80", head)
        self.assertIn("```text", md)
        self.assertIn("└── + palette", md)
        self.assertIn("Color palette", md)
        self.assertIn("├── xaxis", md)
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
