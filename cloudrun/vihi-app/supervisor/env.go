package main

import (
	"os"
	"sort"
	"strings"
)

// expand resolves ${NAME} and ${NAME:-default} against the container environment.
// Unset variables with no default expand to "" (same as a k8s env var whose
// secret key is missing/optional).
func expand(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '$' && i+1 < len(s) && s[i+1] == '{' {
			end := strings.IndexByte(s[i+2:], '}')
			if end >= 0 {
				ref := s[i+2 : i+2+end]
				name, def := ref, ""
				hasDef := false
				if k := strings.Index(ref, ":-"); k >= 0 {
					name, def, hasDef = ref[:k], ref[k+2:], true
				}
				v, ok := os.LookupEnv(name)
				if !ok || v == "" {
					if hasDef {
						v = def
					} else {
						v = ""
					}
				}
				out.WriteString(v)
				i += 2 + end + 1
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

// procEnvKey turns a process name into the prefix used for per-process
// container-level overrides: "user-service" -> "USER_SERVICE__".
func procEnvKey(name string) string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(name)) + "__"
}

// buildEnv layers, lowest precedence first:
//  1. the container environment (secrets + shared config from runtime.env)
//  2. the process's own static env from the table (with ${} expansion)
//  3. container env overrides of the form <PROC>__<KEY>=value
//
// PORT is deliberately dropped from layer 1 for every process except caddy:
// Cloud Run injects PORT=8080 and several services read a bare PORT.
func buildEnv(p Proc) []string {
	merged := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.Contains(k, "__") {
			continue // per-process override, applied below
		}
		merged[k] = v
	}
	if !p.KeepContainerPort {
		delete(merged, "PORT")
		delete(merged, "HOSTNAME")
	}
	for k, v := range p.Env {
		merged[k] = expand(v)
	}
	prefix := procEnvKey(p.Name)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(k, prefix) {
			continue
		}
		merged[strings.TrimPrefix(k, prefix)] = v
	}
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+merged[k])
	}
	return out
}
