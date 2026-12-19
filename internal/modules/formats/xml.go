package formats

import (
	"bytes"
	stdxml "encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// XMLLoader returns the Lua module loader for `require("xml")`.
func XMLLoader() lua.LGFunction {
	return func(L *lua.LState) int {
		mod := L.NewTable()
		L.SetField(mod, "decode", L.NewFunction(xmlDecode))
		L.SetField(mod, "encode", L.NewFunction(xmlEncode))
		L.SetField(mod, "find", L.NewFunction(xmlFind))
		L.SetField(mod, "find_all", L.NewFunction(xmlFindAll))
		L.SetField(mod, "read_file", L.NewFunction(xmlReadFile))
		L.SetField(mod, "write_file", L.NewFunction(xmlWriteFile))
		L.Push(mod)
		return 1
	}
}

type xmlNode struct {
	tag      string
	attrs    map[string]string
	text     strings.Builder
	children []*xmlNode
}

func parseXMLBytes(raw []byte) (*xmlNode, error) {
	dec := stdxml.NewDecoder(bytes.NewReader(raw))
	var stack []*xmlNode
	var root *xmlNode

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case stdxml.StartElement:
			node := &xmlNode{
				tag:   t.Name.Local,
				attrs: make(map[string]string, len(t.Attr)),
			}
			for _, a := range t.Attr {
				name := a.Name.Local
				node.attrs[name] = a.Value
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			} else {
				root = node
			}
			stack = append(stack, node)

		case stdxml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}

		case stdxml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}

	if root == nil {
		return nil, errors.New("xml: empty document")
	}
	return root, nil
}

func xmlNodeToLua(L *lua.LState, n *xmlNode) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("tag", lua.LString(n.tag))

	attrsTbl := L.CreateTable(0, len(n.attrs))
	for k, v := range n.attrs {
		attrsTbl.RawSetString(k, lua.LString(v))
	}
	tbl.RawSetString("attrs", attrsTbl)

	text := strings.TrimSpace(n.text.String())
	tbl.RawSetString("text", lua.LString(text))

	childrenTbl := L.CreateTable(len(n.children), 0)
	for i, c := range n.children {
		childrenTbl.RawSetInt(i+1, xmlNodeToLua(L, c))
	}
	tbl.RawSetString("children", childrenTbl)
	return tbl
}

func xmlDecode(L *lua.LState) int {
	raw := checkBytesArg(L, 1)
	root, err := parseXMLBytes(raw)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(xmlNodeToLua(L, root))
	return 1
}

func xmlReadFile(L *lua.LState) int {
	raw, err := os.ReadFile(L.CheckString(1))
	if err != nil {
		return pushError(L, err)
	}
	root, err := parseXMLBytes(raw)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(xmlNodeToLua(L, root))
	return 1
}

func writeEscapedAttr(buf *bytes.Buffer, val string) error {
	var tmp bytes.Buffer
	if err := stdxml.EscapeText(&tmp, []byte(val)); err != nil {
		return err
	}
	buf.Write(tmp.Bytes())
	return nil
}

func encodeXMLNode(buf *bytes.Buffer, tbl *lua.LTable, pretty bool, indent string, depth int) error {
	tagVal := tbl.RawGetString("tag")
	tagStr, ok := tagVal.(lua.LString)
	if !ok || strings.TrimSpace(string(tagStr)) == "" {
		return errors.New("xml node missing non-empty 'tag' field")
	}
	tag := string(tagStr)

	if pretty && depth > 0 {
		buf.WriteString(strings.Repeat(indent, depth))
	}
	buf.WriteByte('<')
	buf.WriteString(tag)

	if av := tbl.RawGetString("attrs"); av != lua.LNil {
		at, ok := av.(*lua.LTable)
		if !ok {
			return fmt.Errorf("xml node %q: 'attrs' must be a table", tag)
		}
		var keys []string
		at.ForEach(func(k, _ lua.LValue) {
			keys = append(keys, k.String())
		})
		sort.Strings(keys)
		for _, k := range keys {
			buf.WriteByte(' ')
			buf.WriteString(k)
			buf.WriteString(`="`)
			if err := writeEscapedAttr(buf, at.RawGetString(k).String()); err != nil {
				return err
			}
			buf.WriteByte('"')
		}
	}

	text := ""
	if tv := tbl.RawGetString("text"); tv != lua.LNil {
		text = tv.String()
	}

	var children []*lua.LTable
	if cv := tbl.RawGetString("children"); cv != lua.LNil {
		ct, ok := cv.(*lua.LTable)
		if !ok {
			return fmt.Errorf("xml node %q: 'children' must be an array table", tag)
		}
		n := ct.Len()
		children = make([]*lua.LTable, 0, n)
		for i := 1; i <= n; i++ {
			child, ok := ct.RawGetInt(i).(*lua.LTable)
			if !ok {
				return fmt.Errorf("xml node %q: child #%d must be a table", tag, i)
			}
			children = append(children, child)
		}
	}

	if text == "" && len(children) == 0 {
		buf.WriteString("/>")
		return nil
	}

	buf.WriteByte('>')
	if len(children) == 0 {
		if err := stdxml.EscapeText(buf, []byte(text)); err != nil {
			return err
		}
		buf.WriteString("</")
		buf.WriteString(tag)
		buf.WriteByte('>')
		return nil
	}

	if text != "" {
		if err := stdxml.EscapeText(buf, []byte(text)); err != nil {
			return err
		}
	}
	if pretty {
		buf.WriteByte('\n')
	}
	for _, child := range children {
		if err := encodeXMLNode(buf, child, pretty, indent, depth+1); err != nil {
			return err
		}
		if pretty {
			buf.WriteByte('\n')
		}
	}
	if pretty && depth > 0 {
		buf.WriteString(strings.Repeat(indent, depth))
	}
	buf.WriteString("</")
	buf.WriteString(tag)
	buf.WriteByte('>')
	return nil
}

func encodeXMLFromArgs(L *lua.LState, node *lua.LTable, optsIdx int) (string, error) {
	pretty := false
	indent := "  "
	header := false
	if L.GetTop() >= optsIdx && L.Get(optsIdx) != lua.LNil {
		opts := L.CheckTable(optsIdx)
		pretty = lua.LVAsBool(opts.RawGetString("pretty"))
		if iv := opts.RawGetString("indent"); iv != lua.LNil {
			indent = iv.String()
		}
		header = lua.LVAsBool(opts.RawGetString("header"))
	}

	var buf bytes.Buffer
	if header {
		buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	}
	if err := encodeXMLNode(&buf, node, pretty, indent, 0); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func xmlEncode(L *lua.LState) int {
	node := L.CheckTable(1)
	out, err := encodeXMLFromArgs(L, node, 2)
	if err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LString(out))
	return 1
}

func xmlWriteFile(L *lua.LState) int {
	filePath := L.CheckString(1)
	node := L.CheckTable(2)
	out, err := encodeXMLFromArgs(L, node, 3)
	if err != nil {
		return pushError(L, err)
	}
	if err := os.WriteFile(filePath, []byte(out), 0o644); err != nil {
		return pushError(L, err)
	}
	L.Push(lua.LTrue)
	return 1
}

func findXMLFirst(node *lua.LTable, target string) *lua.LTable {
	cv, ok := node.RawGetString("children").(*lua.LTable)
	if !ok {
		return nil
	}
	n := cv.Len()
	for i := 1; i <= n; i++ {
		child, ok := cv.RawGetInt(i).(*lua.LTable)
		if !ok {
			continue
		}
		if child.RawGetString("tag").String() == target {
			return child
		}
		if found := findXMLFirst(child, target); found != nil {
			return found
		}
	}
	return nil
}

func findXMLAll(node *lua.LTable, target string, out *[]*lua.LTable) {
	cv, ok := node.RawGetString("children").(*lua.LTable)
	if !ok {
		return
	}
	n := cv.Len()
	for i := 1; i <= n; i++ {
		child, ok := cv.RawGetInt(i).(*lua.LTable)
		if !ok {
			continue
		}
		if child.RawGetString("tag").String() == target {
			*out = append(*out, child)
		}
		findXMLAll(child, target, out)
	}
}

func xmlFind(L *lua.LState) int {
	node := L.CheckTable(1)
	tag := L.CheckString(2)
	if found := findXMLFirst(node, tag); found != nil {
		L.Push(found)
		return 1
	}
	L.Push(lua.LNil)
	return 1
}

func xmlFindAll(L *lua.LState) int {
	node := L.CheckTable(1)
	tag := L.CheckString(2)
	var matches []*lua.LTable
	findXMLAll(node, tag, &matches)
	tbl := L.CreateTable(len(matches), 0)
	for i, m := range matches {
		tbl.RawSetInt(i+1, m)
	}
	L.Push(tbl)
	return 1
}
