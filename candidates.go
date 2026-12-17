package gentooling

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// RepositoryCandidate is the evaluated metadata Portage records for one
// repository package version.
type RepositoryCandidate struct {
	ID           PackageID
	EAPI         string
	Keywords     []string
	DeclaredUse  []UseDeclaration
	Inherited    []string
	RequiredUse  string
	Dependencies DependencyMetadata
	MetadataPath string
}

type CandidateInventory struct {
	Candidates []RepositoryCandidate
	Issues     []Issue
}

type CandidateOptions struct {
	Integrity IntegrityMode
	Workers   int

	// Category and Package limit the scan to exact names before opening
	// metadata files. Empty values select all categories or packages.
	Category, Package string
	// AcceptEAPI checks the exact cache value before interpreting metadata.
	// Calls may run concurrently. A nil filter keeps raw inventory behavior.
	AcceptEAPI func(string) bool

	// FollowRepositoryLinks permits symbolic links in a trusted repository's
	// md5-cache (PMS 4). Links use the caller's filesystem namespace and
	// can point outside the repository. The default rejects linked entries.
	FollowRepositoryLinks bool
	// Files confines repository reads when a mounted target is supplied.
	Files RepositoryFiles

	afterMetadataRead func(string)
}

type candidateTask struct {
	repository Repository
	category   string
	path       string
}

type candidateResult struct {
	candidate RepositoryCandidate
	issue     *Issue
}

// ReadRepositoryCandidates reads evaluated repository metadata from
// metadata/md5-cache. It never evaluates ebuild shell code.
func ReadRepositoryCandidates(ctx context.Context, repositories []Repository, options CandidateOptions) (CandidateInventory, error) {
	if options.Integrity != AllowPartial && options.Integrity != RequireComplete {
		return CandidateInventory{}, fmt.Errorf("%w: unknown candidate integrity mode %d", ErrInvalidData, options.Integrity)
	}
	if (options.Category != "" && !ValidCategoryName(options.Category)) || (options.Package != "" && !ValidPackageName(options.Package)) {
		return CandidateInventory{}, fmt.Errorf("%w: invalid candidate category or package", ErrInvalidData)
	}
	if options.Workers < 0 {
		return CandidateInventory{}, fmt.Errorf("%w: candidate workers must not be negative", ErrInvalidData)
	}
	if err := ctx.Err(); err != nil {
		return CandidateInventory{}, err
	}
	var tasks []candidateTask
	var issues []Issue
	for _, repository := range repositories {
		if !ValidRepositoryName(repository.Name) || !filepath.IsAbs(repository.Location) {
			return CandidateInventory{}, fmt.Errorf("%w: candidate repository has invalid name or location: %q at %q", ErrInvalidData, repository.Name, repository.Location)
		}
		// Raw inventory may inspect unsupported trees. Policy-aware scans
		// must reject an unsupported repository before opening its cache.
		if options.AcceptEAPI != nil {
			if _, err := options.Files.RepositoryEAPI(repository.Location); err != nil {
				issues = append(issues, Issue{Code: IssueInvalidMetadata, Path: repository.Location, Message: err.Error(), Cause: err})
				continue
			}
		}
		discovered, discoveredIssues, err := candidateTasks(ctx, repository, options)
		if err != nil {
			return CandidateInventory{}, err
		}
		tasks = append(tasks, discovered...)
		issues = append(issues, discoveredIssues...)
	}
	workers := options.Workers
	if workers == 0 {
		workers = runtime.GOMAXPROCS(0)
		if workers > 8 {
			workers = 8
		}
	}
	if workers > len(tasks) {
		workers = len(tasks)
	}
	taskChannel := make(chan candidateTask)
	resultChannel := make(chan candidateResult, len(tasks))
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for task := range taskChannel {
				if err := ctx.Err(); err != nil {
					return
				}
				candidate, issue := readRepositoryCandidate(task, options)
				resultChannel <- candidateResult{candidate: candidate, issue: issue}
			}
		}()
	}
	go func() {
		for _, task := range tasks {
			select {
			case taskChannel <- task:
			case <-ctx.Done():
				close(taskChannel)
				group.Wait()
				close(resultChannel)
				return
			}
		}
		close(taskChannel)
		group.Wait()
		close(resultChannel)
	}()
	var result CandidateInventory
	for item := range resultChannel {
		if item.issue != nil {
			issues = append(issues, *item.issue)
		} else {
			result.Candidates = append(result.Candidates, item.candidate)
		}
	}
	if err := ctx.Err(); err != nil {
		return CandidateInventory{}, err
	}
	sort.Slice(result.Candidates, func(i, j int) bool {
		left, right := result.Candidates[i].ID, result.Candidates[j].ID
		if left.CP() != right.CP() {
			return left.CP() < right.CP()
		}
		leftVersion, _ := ParseVersion(left.Version)
		rightVersion, _ := ParseVersion(right.Version)
		if compared := leftVersion.Compare(rightVersion); compared != 0 {
			return compared < 0
		}
		return left.Repository < right.Repository
	})
	sort.Slice(issues, func(i, j int) bool { return issues[i].Path < issues[j].Path })
	result.Issues = issues
	if options.Integrity == RequireComplete && len(issues) != 0 {
		return result, &IntegrityError{Issues: append([]Issue(nil), issues...)}
	}
	return result, nil
}

func (o CandidateOptions) cacheStat(path string) (os.FileInfo, error) {
	if o.FollowRepositoryLinks {
		return o.Files.Stat(path)
	}
	return o.Files.Lstat(path)
}

func candidateTasks(ctx context.Context, repository Repository, options CandidateOptions) ([]candidateTask, []Issue, error) {
	root := filepath.Join(repository.Location, "metadata", "md5-cache")
	info, err := options.cacheStat(root)
	if err != nil {
		issue := Issue{Code: IssueUnreadableRecord, Path: root, Message: "repository metadata cache is unavailable", Cause: err}
		return nil, []Issue{issue}, nil
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		issue := Issue{Code: IssueInvalidMetadata, Path: root, Message: "repository metadata cache is not a directory", Cause: ErrInvalidData}
		return nil, []Issue{issue}, nil
	}
	categories, err := options.Files.ReadDir(root)
	if err != nil {
		issue := Issue{Code: IssueUnreadableRecord, Path: root, Message: "repository metadata cache is unreadable", Cause: err}
		return nil, []Issue{issue}, nil
	}
	var tasks []candidateTask
	var issues []Issue
	for _, category := range categories {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if category.Name() == "CVS" || strings.HasPrefix(category.Name(), ".") {
			continue
		}
		if options.Category != "" && options.Category != category.Name() {
			continue
		}
		categoryPath := filepath.Join(root, category.Name())
		isDir := category.IsDir()
		if category.Type()&os.ModeSymlink != 0 && options.FollowRepositoryLinks {
			target, err := options.Files.Stat(categoryPath)
			if err != nil {
				issues = append(issues, Issue{Code: IssueUnreadableRecord, Path: categoryPath, Message: "cannot resolve repository category cache", Cause: err})
				continue
			}
			isDir = target.IsDir()
		} else if category.Type()&os.ModeSymlink != 0 {
			issues = append(issues, Issue{Code: IssueInvalidMetadata, Path: categoryPath, Message: "repository category cache is a symlink", Cause: ErrInvalidData})
			continue
		}
		if !isDir {
			continue
		}
		entries, err := options.Files.ReadDir(categoryPath)
		if err != nil {
			issue := Issue{Code: IssueUnreadableRecord, Path: categoryPath, Message: "repository category cache is unreadable", Cause: err}
			issues = append(issues, issue)
			continue
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "CVS" {
				continue
			}
			name, version := splitVersion(entry.Name())
			if name == "CVS" {
				continue
			}
			if options.Package != "" {
				if version == "" || name != options.Package {
					continue
				}
			}
			entryPath := filepath.Join(categoryPath, entry.Name())
			if entry.Type()&os.ModeSymlink != 0 && !options.FollowRepositoryLinks {
				issues = append(issues, Issue{Code: IssueInvalidMetadata, Path: entryPath, Message: "candidate metadata is a symlink", Cause: ErrInvalidData})
				continue
			}
			if entry.Type().IsRegular() || entry.Type()&os.ModeSymlink != 0 {
				tasks = append(tasks, candidateTask{repository: repository, category: category.Name(), path: entryPath})
			}
		}
	}
	return tasks, issues, nil
}

func readRepositoryCandidate(task candidateTask, options CandidateOptions) (RepositoryCandidate, *Issue) {
	id, err := ParsePackageID(task.category + "/" + filepath.Base(task.path))
	if err != nil {
		issue := Issue{Code: IssueMalformedIdentity, Path: task.path, Message: err.Error(), Cause: err}
		return RepositoryCandidate{}, &issue
	}
	id.Repository = task.repository.Name
	info, err := options.cacheStat(task.path)
	if err != nil || !info.Mode().IsRegular() {
		if err == nil {
			err = ErrInvalidData
		}
		issue := Issue{Code: IssueUnreadableRecord, Path: task.path, Package: &id, Message: "candidate metadata is not a regular file", Cause: err}
		return RepositoryCandidate{}, &issue
	}
	file, err := options.Files.Open(task.path)
	if err != nil {
		issue := Issue{Code: IssueUnreadableRecord, Path: task.path, Package: &id, Message: "candidate metadata is unreadable", Cause: err}
		return RepositoryCandidate{}, &issue
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		if err == nil {
			err = ErrConcurrentMutation
		}
		return RepositoryCandidate{}, &Issue{Code: IssueConcurrentMutation, Path: task.path, Package: &id, Message: "candidate changed while opening metadata", Cause: err}
	}
	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	if options.AcceptEAPI != nil {
		scanner.Split(splitCacheLine)
	}
	duplicateEAPI := false
	for scanner.Scan() {
		name, value, found := strings.Cut(scanner.Text(), "=")
		if found {
			if name == "EAPI" {
				_, duplicateEAPI = values[name]
			}
			values[name] = value
		}
	}
	if err := scanner.Err(); err != nil {
		issue := Issue{Code: IssueUnreadableRecord, Path: task.path, Package: &id, Message: "candidate metadata could not be read", Cause: err}
		return RepositoryCandidate{}, &issue
	}
	if options.afterMetadataRead != nil {
		options.afterMetadataRead(task.path)
	}
	after, err := options.cacheStat(task.path)
	if err != nil || !os.SameFile(info, after) || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		if err == nil {
			err = ErrConcurrentMutation
		}
		issue := Issue{Code: IssueConcurrentMutation, Path: task.path, Package: &id, Message: "candidate metadata changed while it was read", Cause: err}
		return RepositoryCandidate{}, &issue
	}
	if options.AcceptEAPI != nil && (duplicateEAPI || values["EAPI"] == "" || !options.AcceptEAPI(values["EAPI"])) {
		issue := newIssue(IssueInvalidMetadata, task.path, &id, "unsupported, missing or duplicate candidate EAPI", ErrInvalidData)
		return RepositoryCandidate{}, &issue
	}
	if values["EAPI"] == "" || values["SLOT"] == "" {
		issue := Issue{Code: IssueInvalidMetadata, Path: task.path, Package: &id, Message: "candidate metadata lacks EAPI or SLOT", Cause: ErrInvalidData}
		return RepositoryCandidate{}, &issue
	}
	slot, subslot, valid := splitSlot(values["SLOT"])
	if !valid {
		issue := newIssue(IssueInvalidMetadata, task.path, &id, "invalid candidate SLOT", ErrInvalidData)
		return RepositoryCandidate{}, &issue
	}
	id.Slot, id.Subslot = slot, subslot
	inherited, err := CachedEclasses(values["_eclasses_"], values["INHERITED"])
	if err != nil {
		issue := newIssue(IssueInvalidMetadata, task.path, &id, "candidate metadata has malformed _eclasses_", err)
		return RepositoryCandidate{}, &issue
	}
	candidate := RepositoryCandidate{
		ID: id, EAPI: values["EAPI"], Keywords: strings.Fields(values["KEYWORDS"]),
		Inherited: inherited, RequiredUse: values["REQUIRED_USE"],
		Dependencies: DependencyMetadata{
			Depend: values["DEPEND"], RDepend: values["RDEPEND"], BDepend: values["BDEPEND"],
			IDepend: values["IDEPEND"], PDepend: values["PDEPEND"],
		},
		MetadataPath: task.path,
	}
	for _, declaration := range strings.Fields(values["IUSE"]) {
		candidate.DeclaredUse = append(candidate.DeclaredUse, parseUseDeclaration(declaration))
	}
	return candidate, nil
}

// CachedEclasses extracts the transitive closure from name/digest pairs.
// A legacy INHERITED list is a fallback only when pairs are absent or empty.
// This checks the pair count. Callers must verify digests before trusting a cache.
func CachedEclasses(pairs, legacy string) ([]string, error) {
	fields := strings.Fields(pairs)
	if len(fields) == 0 {
		return strings.Fields(legacy), nil
	}
	if len(fields)%2 != 0 {
		return nil, ErrInvalidData
	}
	for i := 0; i < len(fields); i += 2 {
		fields[i/2] = fields[i]
	}
	return fields[:len(fields)/2], nil
}

func parseUseDeclaration(value string) UseDeclaration {
	declaration := UseDeclaration{Name: value}
	if strings.HasPrefix(value, "+") {
		declaration.Name, declaration.Default = strings.TrimPrefix(value, "+"), UseDefaultEnabled
	} else if strings.HasPrefix(value, "-") {
		declaration.Name, declaration.Default = strings.TrimPrefix(value, "-"), UseDefaultDisabled
	}
	return declaration
}

// Unlike bufio.ScanLines, keep any CR in the identifier. A filter
// must see the exact value between '=' and the LF delimiter.
func splitCacheLine(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}
