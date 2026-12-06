package catalog

import "strings"

const structWrapper = "nodes.Struct["

func SourceName(registeredType string) string {
	short := shorten(registeredType)
	if strings.HasPrefix(short, structWrapper) && strings.HasSuffix(short, "]") {
		short = short[len(structWrapper) : len(short)-1]
	}

	base, arguments := short, ""
	if bracket := strings.Index(short, "["); bracket != -1 {
		base, arguments = short[:bracket], short[bracket:]
	}
	if dot := strings.LastIndex(base, "."); dot != -1 {
		if trimmed := strings.TrimSuffix(base[dot+1:], "Node"); trimmed != "" {
			base = base[:dot+1] + trimmed
		}
	}
	return base + arguments
}

func typeOf(portType string) Type {
	return Type(shorten(strings.TrimPrefix(portType, "*")))
}

func shorten(name string) string {
	if !strings.ContainsAny(name, "/ ") {
		return name
	}
	out := make([]byte, 0, len(name))
	pathStart := 0
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c == '/' && pathStart < len(out):
			out = out[:pathStart]
		case c == ' ':
			pathStart = len(out)
		case isPathByte(c):
			out = append(out, c)
		default:
			out = append(out, c)
			pathStart = len(out)
		}
	}
	return string(out)
}

func isPathByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-'
}
