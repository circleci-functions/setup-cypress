// Package testsuite checks a project against what `circleci testsuite run
// --runner=cypress` will do with it: run a suite the project defines, or fall
// back to testsuite's default Cypress suite, which finds specs and reports
// them in a fixed way. A project that does not fit the default suite fails
// deep in testsuite's output, or worse, passes having run only some specs.
package testsuite

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// The default Cypress suite runs `find ./cypress/e2e -type f -name '*.cy.*'`
// from the working directory, and Cypress with cypress-circleci-reporter.
const (
	specDir      = "cypress/e2e"
	specPattern  = "*.cy.*"
	reporterName = "cypress-circleci-reporter"
)

// Defines reports whether a test-suites.yml testsuite could read when run in
// dir defines a suite called name. testsuite reads .circleci/test-suites.yml
// from the directory it runs in or the repository's root, so every one from
// dir up to the root is read. Any of them defining the suite counts: a check
// that wrongly skips costs a clearer error, while one that wrongly runs would
// fail a suite the project defined.
//
// A file that cannot be read or parsed counts as defining the suite, so
// testsuite reports the problem in its own terms.
func Defines(dir, name string) bool {
	for d := dir; ; d = filepath.Dir(d) {
		if defines(filepath.Join(d, ".circleci", "test-suites.yml"), name) {
			return true
		}
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil || filepath.Dir(d) == d {
			return false
		}
	}
}

func defines(path, name string) bool {
	b, err := os.ReadFile(path) //nolint:gosec // the project's own config
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	for {
		var suite struct {
			Name string `yaml:"name"`
		}
		err := dec.Decode(&suite)
		if errors.Is(err, io.EOF) {
			return false
		}
		if err != nil || suite.Name == name {
			return true
		}
	}
}

// Fit is how a project fits testsuite's default Cypress suite.
type Fit struct {
	// Outside are specs named like the default suite's but outside the
	// directory it searches, so it will not run them. Relative to the
	// project, sorted.
	Outside []string
}

// CheckDefaultCypress checks the project in dir can run as testsuite's
// default Cypress suite, and returns an error naming what to change if it
// cannot: specs to discover, and the reporter it runs them with. Specs it
// would miss are returned rather than failed on, since they may be component
// specs or a suite another job runs.
func CheckDefaultCypress(dir string) (Fit, error) {
	var found, outside []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		inSpecDir := strings.HasPrefix(filepath.ToSlash(rel)+"/", specDir+"/")
		// Dependencies and tool directories are skipped to keep the walk
		// short, except where the default suite itself looks.
		if d.IsDir() && path != dir && !inSpecDir && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if ok, _ := filepath.Match(specPattern, d.Name()); !ok {
			return nil
		}
		if inSpecDir {
			found = append(found, rel)
		} else {
			outside = append(outside, rel)
		}
		return nil
	})
	if err != nil {
		return Fit{}, err
	}
	sort.Strings(outside)
	fit := Fit{Outside: outside}

	if len(found) == 0 {
		return fit, fmt.Errorf("no %s specs under %s in %s, where testsuite's default Cypress suite looks: "+
			"define the suite in .circleci/test-suites.yml, with a discover command that lists your specs "+
			"(circleci testsuite generate <suite> --template=cypress writes one to start from)", specPattern, specDir, dir)
	}
	// Cypress looks for a reporter in the project and its node_modules only.
	if _, err := os.Stat(filepath.Join(dir, "node_modules", reporterName)); err != nil {
		return fit, fmt.Errorf("%s is not installed in %s: testsuite's default Cypress suite reports with it. "+
			"Add it and mocha as dev dependencies, or define the suite in .circleci/test-suites.yml with a reporter you have", reporterName, dir)
	}
	return fit, nil
}
