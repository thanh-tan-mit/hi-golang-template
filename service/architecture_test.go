package architecture

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const serviceModule = "github.com/thanh-tan-mit/hi-golang-template/service"

var infrastructure = map[string]bool{
	"bootstrap": true,
	"config":    true,
	"migrate":   true,
}

// featureCores are subdirectories of a feature that are not adapters.
var featureCores = map[string]bool{
	"domain":    true,
	"constants": true,
}

// sharedHelpers are feature-local packages an adapter may import.
// The key is "<feature>/<dir>". marketrate/remote is the HTTP helper used by
// every provider client. A helper itself may import only that feature's
// constants and domain.
var sharedHelpers = map[string]bool{
	"marketrate/remote": true,
}

type fileImport struct {
	path    string
	imports []string
}

func TestImportRulesHold(t *testing.T) {
	files := mustCollect(t)
	module := mustModule(t)
	if err := validate(files, module); err != nil {
		t.Fatal(err)
	}
}

func TestEachImportRule(t *testing.T) {
	const module = serviceModule
	cases := []struct {
		name     string
		path     string
		imported string
		want     string
	}{
		{name: "domain gin", path: "internal/order/domain/bad.go", imported: "github.com/gin-gonic/gin", want: "framework"},
		{name: "domain http", path: "internal/order/domain/bad.go", imported: "net/http", want: "framework"},
		{name: "domain sql", path: "internal/billing/domain/bad.go", imported: "database/sql", want: "framework"},
		{name: "domain gorm", path: "internal/order/domain/bad.go", imported: "gorm.io/gorm", want: "framework"},
		{name: "undeclared directory is an adapter", path: "internal/payment/grpcapi/server.go", imported: module + "/internal/payment/mysqlstore", want: "adapter"},
		{name: "new feature imports order", path: "internal/billing/pay.go", imported: module + "/internal/order", want: "another feature"},
		{name: "order root imports marketrate", path: "internal/order/create_order.go", imported: module + "/internal/marketrate", want: "another feature"},
		{name: "feature root gin", path: "internal/billing/pay.go", imported: "github.com/gin-gonic/gin", want: "Gin"},
		{name: "feature root gorm", path: "internal/order/create_order.go", imported: "gorm.io/gorm", want: "GORM"},
		{name: "consumer imports mysqlstore", path: "internal/order/consumer/consumer.go", imported: module + "/internal/order/mysqlstore", want: "adapter"},
		{name: "httpapi imports feature root", path: "internal/order/httpapi/handler.go", imported: module + "/internal/order", want: ""},
		{name: "mysqlstore imports domain", path: "internal/order/mysqlstore/repository.go", imported: module + "/internal/order/domain", want: ""},
		{name: "consumer imports constants", path: "internal/order/consumer/consumer.go", imported: module + "/internal/order/constants", want: ""},
		{name: "httpapi may import gin", path: "internal/order/httpapi/handler.go", imported: "github.com/gin-gonic/gin", want: ""},
		{name: "feature root may import database/sql", path: "internal/order/create_order.go", imported: "database/sql", want: ""},
		{name: "kit imports service", path: "kit/database/database.go", imported: module + "/internal/order", want: "service"},
		{name: "bootstrap may import features", path: "internal/bootstrap/wire.go", imported: module + "/internal/order", want: ""},
		{name: "provider client may import remote", path: "internal/marketrate/coinbase/client.go", imported: module + "/internal/marketrate/remote", want: ""},
		{name: "provider implements the feature port", path: "internal/marketrate/coinbase/client.go", imported: module + "/internal/marketrate", want: ""},
		{name: "domain may import its constants", path: "internal/order/domain/order.go", imported: module + "/internal/order/constants", want: ""},
		{name: "feature root may import its domain", path: "internal/order/create_order.go", imported: module + "/internal/order/domain", want: ""},
		{name: "remote helper may import constants", path: "internal/marketrate/remote/remote.go", imported: module + "/internal/marketrate/constants", want: ""},
		{name: "remote helper may import domain", path: "internal/marketrate/remote/remote.go", imported: module + "/internal/marketrate/domain", want: ""},
		{name: "feature root imports its adapter", path: "internal/order/create_order.go", imported: module + "/internal/order/mysqlstore", want: "only its own domain and constants"},
		{name: "feature root imports a helper", path: "internal/marketrate/fallback.go", imported: module + "/internal/marketrate/remote", want: "only its own domain and constants"},
		{name: "domain imports its adapter", path: "internal/order/domain/bad.go", imported: module + "/internal/order/mysqlstore", want: "another internal package"},
		{name: "domain imports bootstrap", path: "internal/order/domain/bad.go", imported: module + "/internal/bootstrap", want: "another internal package"},
		{name: "feature root imports config", path: "internal/order/create_order.go", imported: module + "/internal/config", want: "only its own domain and constants"},
		{name: "feature root imports bootstrap", path: "internal/order/create_order.go", imported: module + "/internal/bootstrap", want: "only its own domain and constants"},
		{name: "remote helper imports an adapter", path: "internal/marketrate/remote/remote.go", imported: module + "/internal/marketrate/coinbase", want: "helper may import only constants and domain"},
		{name: "remote helper imports bootstrap", path: "internal/marketrate/remote/remote.go", imported: module + "/internal/bootstrap", want: "helper may import only constants and domain"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validate([]fileImport{{path: tc.path, imports: []string{tc.imported}}}, module)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func mustModule(t *testing.T) string {
	t.Helper()
	module, err := readModule("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	return module
}

func mustCollect(t *testing.T) []fileImport {
	t.Helper()
	roots := []string{"."}
	kit, err := kitDir()
	if err != nil {
		t.Fatal(err)
	}
	if kit != "" {
		roots = append(roots, kit)
	}
	var files []fileImport
	for _, root := range roots {
		found, err := collect(root)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	return files
}

func kitDir() (string, error) {
	sibling := filepath.Join("..", "kit")
	if info, err := os.Stat(sibling); err == nil && info.IsDir() {
		return sibling, nil
	}
	body, err := os.ReadFile("go.mod")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "replace ") || !strings.Contains(line, "=>") {
			continue
		}
		_, path, ok := strings.Cut(line, "=>")
		if !ok {
			continue
		}
		path = strings.TrimSpace(path)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path, nil
		}
	}
	return "", nil
}

func readModule(path string) (string, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
	}
	return "", os.ErrNotExist
}

func collect(root string) ([]fileImport, error) {
	var files []fileImport
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "vendor" || entry.Name() == ".git") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		item := fileImport{path: filepath.ToSlash(path)}
		for _, spec := range parsed.Imports {
			item.imports = append(item.imports, strings.Trim(spec.Path.Value, `"`))
		}
		files = append(files, item)
		return nil
	})
	return files, err
}

func validate(files []fileImport, module string) error {
	var problems []string
	for _, file := range files {
		for _, imported := range file.imports {
			if reason := violation(file.path, imported, module); reason != "" {
				problems = append(problems, file.path+" imports "+imported+": "+reason)
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return &importError{problems: problems}
}

func violation(path, imported, module string) string {
	path = filepath.ToSlash(path)
	if strings.Contains(path, "/domain/") && domainForbidden(imported) {
		return "domain must not import a framework, HTTP or SQL"
	}
	if isKitPath(path) && (imported == module || strings.HasPrefix(imported, module+"/")) {
		return "kit must not import service"
	}
	feature, ok := featureOf(path)
	if !ok {
		return ""
	}
	if other, importedOK := featureFromImport(imported, module); importedOK && other != feature {
		return "feature must not import another feature"
	}
	if isFeatureRoot(path, feature) && isGinOrGORM(imported) {
		return "feature root must not import Gin or GORM"
	}
	if isDomainPath(path, feature) {
		if reason := domainInternalViolation(feature, imported, module); reason != "" {
			return reason
		}
	}
	if isFeatureRoot(path, feature) {
		if reason := featureRootInternalViolation(feature, imported, module); reason != "" {
			return reason
		}
	}
	if isHelperPath(path, feature) {
		if reason := helperInternalViolation(feature, imported, module); reason != "" {
			return reason
		}
	}
	if _, isAdapter := adapterOf(path, feature); isAdapter && !adapterMayImport(feature, imported, module) {
		return "adapter may import only its feature root, domain, constants and a declared helper"
	}
	return ""
}

func isServiceInternal(imported, module string) bool {
	prefix := module + "/internal/"
	return imported == module+"/internal" || strings.HasPrefix(imported, prefix)
}

func featurePackage(module, feature, dir string) string {
	base := module + "/internal/" + feature
	if dir == "" {
		return base
	}
	return base + "/" + dir
}

func importsFeaturePackage(imported, module, feature, dir string) bool {
	base := featurePackage(module, feature, dir)
	return imported == base || strings.HasPrefix(imported, base+"/")
}

func domainInternalViolation(feature, imported, module string) string {
	if !isServiceInternal(imported, module) {
		return ""
	}
	if importsFeaturePackage(imported, module, feature, "constants") {
		return ""
	}
	return "domain must not import another internal package"
}

func featureRootInternalViolation(feature, imported, module string) string {
	if !isServiceInternal(imported, module) {
		return ""
	}
	if importsFeaturePackage(imported, module, feature, "domain") || importsFeaturePackage(imported, module, feature, "constants") {
		return ""
	}
	return "feature root may import only its own domain and constants"
}

func helperInternalViolation(feature, imported, module string) string {
	if !isServiceInternal(imported, module) {
		return ""
	}
	if importsFeaturePackage(imported, module, feature, "constants") || importsFeaturePackage(imported, module, feature, "domain") {
		return ""
	}
	return "helper may import only constants and domain"
}

func isDomainPath(path, feature string) bool {
	return strings.Contains(path, "internal/"+feature+"/domain/")
}

func isHelperPath(path, feature string) bool {
	prefix := "internal/" + feature + "/"
	i := strings.Index(path, prefix)
	if i < 0 {
		return false
	}
	dir, _, found := strings.Cut(path[i+len(prefix):], "/")
	return found && sharedHelpers[feature+"/"+dir]
}

func featureOf(path string) (string, bool) {
	const marker = "internal/"
	i := strings.Index(path, marker)
	if i < 0 {
		return "", false
	}
	rest := path[i+len(marker):]
	name, _, found := strings.Cut(rest, "/")
	if !found || name == "" || infrastructure[name] {
		return "", false
	}
	return name, true
}

func featureFromImport(imported, module string) (string, bool) {
	prefix := module + "/internal/"
	if !strings.HasPrefix(imported, prefix) {
		return "", false
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(imported, prefix), "/")
	if name == "" || infrastructure[name] {
		return "", false
	}
	return name, true
}

func isFeatureRoot(path, feature string) bool {
	prefix := "internal/" + feature + "/"
	i := strings.Index(path, prefix)
	if i < 0 {
		return false
	}
	return !strings.Contains(path[i+len(prefix):], "/")
}

func adapterOf(path, feature string) (string, bool) {
	prefix := "internal/" + feature + "/"
	i := strings.Index(path, prefix)
	if i < 0 {
		return "", false
	}
	dir, _, found := strings.Cut(path[i+len(prefix):], "/")
	if !found || featureCores[dir] || sharedHelpers[feature+"/"+dir] {
		return "", false
	}
	return dir, true
}

func adapterMayImport(feature, imported, module string) bool {
	prefix := module + "/internal/" + feature
	switch {
	case imported == prefix:
		return true
	case imported == prefix+"/domain" || strings.HasPrefix(imported, prefix+"/domain/"):
		return true
	case imported == prefix+"/constants" || strings.HasPrefix(imported, prefix+"/constants/"):
		return true
	case sharedHelperImport(feature, imported, module):
		return true
	case imported == module || strings.HasPrefix(imported, module+"/"):
		return false
	default:
		return true
	}
}

func sharedHelperImport(feature, imported, module string) bool {
	prefix := module + "/internal/" + feature + "/"
	if !strings.HasPrefix(imported, prefix) {
		return false
	}
	dir, _, _ := strings.Cut(strings.TrimPrefix(imported, prefix), "/")
	return sharedHelpers[feature+"/"+dir]
}

func isKitPath(path string) bool {
	return strings.HasPrefix(path, "kit/") || strings.Contains(path, "/kit/")
}

func domainForbidden(imported string) bool {
	switch {
	case imported == "net/http" || strings.HasPrefix(imported, "net/http/"):
		return true
	case imported == "database/sql" || strings.HasPrefix(imported, "database/sql/"):
		return true
	case imported == "github.com/gin-gonic/gin" || strings.HasPrefix(imported, "github.com/gin-gonic/gin/"):
		return true
	case imported == "gorm.io/gorm" || strings.HasPrefix(imported, "gorm.io/"):
		return true
	default:
		return false
	}
}

func isGinOrGORM(imported string) bool {
	return imported == "github.com/gin-gonic/gin" || imported == "gorm.io/gorm" || imported == "gorm.io/driver/mysql" || strings.HasPrefix(imported, "gorm.io/")
}

type importError struct{ problems []string }

func (e *importError) Error() string { return strings.Join(e.problems, "\n") }
