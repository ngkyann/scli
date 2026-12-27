package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	maxMetadataBytes = 1 << 20   // 1 MiB for release JSON / checksums
	maxBinaryBytes   = 256 << 20 // 256 MiB for downloaded binary
)

type githubRelease struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func isAllowedUpdateHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	return h == "github.com" || h == "api.github.com" || strings.HasSuffix(h, ".githubusercontent.com")
}

func (a *app) validateUpdateURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("URL cập nhật không hợp lệ: %w", err)
	}
	if strings.TrimSpace(a.releaseAPIBase) != "" {
		if u.Scheme != "https" && u.Scheme != "http" {
			return fmt.Errorf("scheme không được phép: %s", u.Scheme)
		}
		return nil
	}
	if u.Scheme != "https" {
		return fmt.Errorf("từ chối tải qua giao thức không bảo mật %q (bắt buộc https)", u.Scheme)
	}
	if !isAllowedUpdateHost(u.Hostname()) {
		return fmt.Errorf("từ chối host cập nhật không tin cậy: %s", u.Hostname())
	}
	return nil
}

func (a *app) getHTTPClient() *http.Client {
	if a.httpClient != nil {
		return a.httpClient
	}
	tr := &http.Transport{
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("quá nhiều lần chuyển hướng HTTP")
			}
			if strings.TrimSpace(a.releaseAPIBase) == "" {
				if req.URL.Scheme != "https" || !isAllowedUpdateHost(req.URL.Hostname()) {
					return fmt.Errorf("từ chối redirect không an toàn tới %s", req.URL.String())
				}
			}
			return nil
		},
	}
}

func (a *app) getReleaseAPIBase() string {
	if base := strings.TrimRight(strings.TrimSpace(a.releaseAPIBase), "/"); base != "" {
		return base
	}
	return "https://api.github.com"
}

func isValidRepoSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func repositoryOwnerName(value string) (string, bool) {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(lower, "https://github.com/"):
		value = value[len("https://github.com/"):]
	case strings.HasPrefix(lower, "git@github.com:"):
		value = value[len("git@github.com:"):]
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return "", false
	}
	value = strings.TrimRight(value, "/")
	if strings.HasSuffix(strings.ToLower(value), ".git") {
		value = value[:len(value)-4]
	}
	value = strings.TrimRight(value, "/")
	if value == "" || strings.ContainsAny(value, " \t\r\n?#\\@:") || strings.Count(value, "/") != 1 {
		return "", false
	}
	parts := strings.SplitN(value, "/", 2)
	owner, repo := parts[0], parts[1]
	if !isValidRepoSegment(owner) || !isValidRepoSegment(repo) {
		return "", false
	}
	return owner + "/" + repo, true
}

type semver struct {
	major int
	minor int
	patch int
	pre   []string
	build string
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidSemverIdent(s string, allowLeadingZero bool) bool {
	if s == "" {
		return false
	}
	allDigits := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isAlpha := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '-'
		if !isDigit && !isAlpha {
			return false
		}
		if !isDigit {
			allDigits = false
		}
	}
	if allDigits && !allowLeadingZero && len(s) > 1 && s[0] == '0' {
		return false
	}
	return true
}

func parseSemverCorePart(s string) (int, bool) {
	if !isASCIIDigits(s) {
		return 0, false
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func parseSemver(s string) (semver, bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "v") || strings.HasPrefix(s, "V") {
		s = s[1:]
	}
	if s == "" {
		return semver{}, false
	}
	var build string
	if i := strings.IndexByte(s, '+'); i >= 0 {
		build = s[i+1:]
		if build == "" {
			return semver{}, false
		}
		for _, id := range strings.Split(build, ".") {
			if !isValidSemverIdent(id, true) {
				return semver{}, false
			}
		}
		s = s[:i]
	}
	var pre []string
	if i := strings.IndexByte(s, '-'); i >= 0 {
		preStr := s[i+1:]
		if preStr == "" {
			return semver{}, false
		}
		pre = strings.Split(preStr, ".")
		for _, id := range pre {
			if !isValidSemverIdent(id, false) {
				return semver{}, false
			}
		}
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	maj, ok1 := parseSemverCorePart(parts[0])
	min, ok2 := parseSemverCorePart(parts[1])
	pat, ok3 := parseSemverCorePart(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return semver{}, false
	}
	return semver{major: maj, minor: min, patch: pat, pre: pre, build: build}, true
}

func compareSemver(aStr, bStr string) (int, bool) {
	a, ok1 := parseSemver(aStr)
	b, ok2 := parseSemver(bStr)
	if !ok1 || !ok2 {
		return 0, false
	}
	if a.major != b.major {
		return cmpInt(a.major, b.major), true
	}
	if a.minor != b.minor {
		return cmpInt(a.minor, b.minor), true
	}
	if a.patch != b.patch {
		return cmpInt(a.patch, b.patch), true
	}
	if len(a.pre) == 0 && len(b.pre) == 0 {
		return 0, true
	}
	if len(a.pre) == 0 {
		return 1, true
	}
	if len(b.pre) == 0 {
		return -1, true
	}
	limit := len(a.pre)
	if len(b.pre) < limit {
		limit = len(b.pre)
	}
	for i := 0; i < limit; i++ {
		idA, idB := a.pre[i], b.pre[i]
		numA, numB := isASCIIDigits(idA), isASCIIDigits(idB)
		if numA && numB {
			if len(idA) != len(idB) {
				return cmpInt(len(idA), len(idB)), true
			}
			if idA != idB {
				if idA < idB {
					return -1, true
				}
				return 1, true
			}
			continue
		}
		if numA != numB {
			if numA {
				return -1, true
			}
			return 1, true
		}
		if idA != idB {
			if idA < idB {
				return -1, true
			}
			return 1, true
		}
	}
	return cmpInt(len(a.pre), len(b.pre)), true
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func parseChecksums(data []byte) map[string]string {
	result := map[string]string{}
	conflict := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			continue
		}
		if _, err := hex.DecodeString(sum); err != nil {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(fields[1], "*"), "./")
		if conflict[name] {
			continue
		}
		if prev, exists := result[name]; exists && prev != sum {
			delete(result, name)
			conflict[name] = true
			continue
		}
		result[name] = sum
	}
	return result
}

func verifyFileSHA256(path, expectedHex string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, expectedHex) {
		return fmt.Errorf("SHA256 không khớp (mong đợi %s, thực tế %s)", strings.ToLower(expectedHex), actual)
	}
	return nil
}

func escapeBatchPath(path string) string {
	return strings.ReplaceAll(path, "%", "%%")
}

func validateBatchPath(paths ...string) error {
	for _, p := range paths {
		if strings.ContainsAny(p, "\"\r\n\x00") {
			return errors.New("đường dẫn chứa ký tự không hợp lệ cho script Windows")
		}
	}
	return nil
}

func (a *app) newGitHubRequest(url, accept string) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", "scli-updater/"+a.appVersion())
	if strings.HasPrefix(url, a.getReleaseAPIBase()+"/") {
		if tok := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	return req, nil
}

func (a *app) update(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("update")
		return 0
	}
	checkOnly := false
	for _, arg := range args {
		switch arg {
		case "--check":
			checkOnly = true
		default:
			fmt.Fprintf(a.err, "Tham số không hợp lệ: %s\nCú pháp: scli update [--check]\n", arg)
			return 2
		}
	}

	repoURL := strings.TrimSpace(os.Getenv("SCLI_REPOSITORY_URL"))
	repoOverridden := repoURL != ""
	if repoURL == "" {
		repoURL = strings.TrimSpace(os.Getenv("SCLI_REPOSITORY"))
		repoOverridden = repoURL != ""
	}
	if repoURL == "" {
		repoURL = strings.TrimSpace(a.appRepository())
	}
	repo, ok := repositoryOwnerName(repoURL)
	if !ok {
		fmt.Fprintln(a.err, "Binary này chưa được liên kết với GitHub repository. Hãy cài binary từ GitHub Releases hoặc build trong repository có remote origin.")
		return 2
	}
	if repoOverridden {
		fmt.Fprintf(a.err, "Lưu ý: đang dùng repository ghi đè qua biến môi trường (%s).\n", repo)
	}

	client := a.getHTTPClient()
	req, err := a.newGitHubRequest(a.getReleaseAPIBase()+"/repos/"+repo+"/releases/latest", "application/vnd.github+json")
	if err != nil {
		fmt.Fprintf(a.err, "Không tạo được request cập nhật: %v\n", err)
		return 1
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(a.err, "Không kiểm tra được bản cập nhật: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		fmt.Fprintf(a.err, "GitHub API giới hạn tốc độ (HTTP %d). Thử lại sau hoặc đặt GITHUB_TOKEN.\n", resp.StatusCode)
		return 1
	}
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(a.err, "GitHub trả về HTTP %d khi kiểm tra release.\n", resp.StatusCode)
		return 1
	}

	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxMetadataBytes)).Decode(&release); err != nil {
		fmt.Fprintf(a.err, "Dữ liệu release không hợp lệ: %v\n", err)
		return 1
	}
	if release.Draft || release.Prerelease || release.TagName == "" {
		fmt.Fprintln(a.err, "Không tìm thấy GitHub release ổn định.")
		return 1
	}

	latest := strings.TrimPrefix(strings.TrimPrefix(release.TagName, "v"), "V")
	curVer := a.appVersion()
	current := strings.TrimPrefix(strings.TrimPrefix(curVer, "v"), "V")
	if cmp, ok := compareSemver(latest, current); ok {
		if cmp == 0 {
			fmt.Fprintf(a.out, "SCLI đã ở phiên bản mới nhất (%s).\n", curVer)
			return 0
		}
		if cmp < 0 {
			fmt.Fprintf(a.out, "Phiên bản hiện tại (%s) mới hơn release mới nhất (%s); không hạ cấp.\n", curVer, release.TagName)
			return 0
		}
	} else {
		if _, curIsSemver := parseSemver(curVer); curIsSemver {
			fmt.Fprintf(a.err, "Tag release %q không phải SemVer 2.0.0 hợp lệ.\n", release.TagName)
			return 1
		}
		if latest == current {
			fmt.Fprintf(a.out, "SCLI đã ở phiên bản mới nhất (%s).\n", curVer)
			return 0
		}
	}

	if checkOnly {
		fmt.Fprintf(a.out, "Có bản cập nhật mới: %s -> %s\nChạy \"scli update\" để cập nhật.\n", curVer, release.TagName)
		return 0
	}

	assetName := fmt.Sprintf("scli-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		assetName += ".exe"
	}
	assetURL := ""
	checksumsURL := ""
	for _, asset := range release.Assets {
		if asset.Name == assetName {
			assetURL = asset.URL
		} else if asset.Name == "checksums.txt" {
			checksumsURL = asset.URL
		}
	}
	if assetURL == "" {
		fmt.Fprintf(a.err, "Release %s không có file %s.\n", release.TagName, assetName)
		return 1
	}
	if checksumsURL == "" {
		fmt.Fprintf(a.err, "Release %s thiếu checksums.txt nên từ chối cập nhật để đảm bảo an toàn.\n", release.TagName)
		return 1
	}

	if err := a.validateUpdateURL(checksumsURL); err != nil {
		fmt.Fprintf(a.err, "URL checksums.txt bị từ chối: %v\n", err)
		return 1
	}
	if err := a.validateUpdateURL(assetURL); err != nil {
		fmt.Fprintf(a.err, "URL binary cập nhật bị từ chối: %v\n", err)
		return 1
	}
	csReq, err := a.newGitHubRequest(checksumsURL, "")
	if err != nil {
		fmt.Fprintf(a.err, "Không tạo được request tải checksums.txt: %v\n", err)
		return 1
	}
	csResp, err := client.Do(csReq)
	if err != nil {
		fmt.Fprintf(a.err, "Không tải được checksums.txt: %v\n", err)
		return 1
	}
	csData, csReadErr := io.ReadAll(io.LimitReader(csResp.Body, maxMetadataBytes+1))
	_ = csResp.Body.Close()
	if csResp.StatusCode == http.StatusForbidden || csResp.StatusCode == http.StatusTooManyRequests {
		fmt.Fprintf(a.err, "Tải checksums.txt bị giới hạn tốc độ (HTTP %d). Thử lại sau hoặc đặt GITHUB_TOKEN.\n", csResp.StatusCode)
		return 1
	}
	if csResp.StatusCode != http.StatusOK || csReadErr != nil {
		fmt.Fprintf(a.err, "Tải checksums.txt thất bại (HTTP %d).\n", csResp.StatusCode)
		return 1
	}
	if len(csData) > maxMetadataBytes {
		fmt.Fprintln(a.err, "checksums.txt vượt giới hạn kích thước cho phép.")
		return 1
	}
	expectedHash, hasHash := parseChecksums(csData)[assetName]
	if !hasHash {
		fmt.Fprintf(a.err, "Không tìm thấy SHA256 của %s trong checksums.txt.\n", assetName)
		return 1
	}

	downloadReq, err := a.newGitHubRequest(assetURL, "")
	if err != nil {
		fmt.Fprintf(a.err, "Không tạo được request tải bản cập nhật: %v\n", err)
		return 1
	}
	downloadResp, err := client.Do(downloadReq)
	if err != nil {
		fmt.Fprintf(a.err, "Không tải được bản cập nhật: %v\n", err)
		return 1
	}
	defer downloadResp.Body.Close()
	if downloadResp.StatusCode == http.StatusForbidden || downloadResp.StatusCode == http.StatusTooManyRequests {
		fmt.Fprintf(a.err, "Tải bản cập nhật bị giới hạn tốc độ (HTTP %d). Thử lại sau hoặc đặt GITHUB_TOKEN.\n", downloadResp.StatusCode)
		return 1
	}
	if downloadResp.StatusCode != http.StatusOK {
		fmt.Fprintf(a.err, "Tải bản cập nhật thất bại: HTTP %d.\n", downloadResp.StatusCode)
		return 1
	}

	if strings.TrimSpace(a.exe) == "" {
		fmt.Fprintln(a.err, "Không xác định được đường dẫn executable hiện tại.")
		return 1
	}
	tmp, err := os.CreateTemp(filepath.Dir(a.exe), ".scli-update-*")
	if err != nil {
		fmt.Fprintf(a.err, "Không tạo được file tạm: %v\n", err)
		return 1
	}
	tmpPath := tmp.Name()
	n, copyErr := io.Copy(tmp, io.LimitReader(downloadResp.Body, maxBinaryBytes+1))
	syncErr := tmp.Sync()
	closeErr := tmp.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil || n > maxBinaryBytes {
		_ = os.Remove(tmpPath)
		fmt.Fprintln(a.err, "Không ghi được file cập nhật hoặc dung lượng vượt giới hạn.")
		return 1
	}

	if err := verifyFileSHA256(tmpPath, expectedHash); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintf(a.err, "Xác thực bản cập nhật thất bại: %v\n", err)
		return 1
	}

	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o755); err != nil {
			_ = os.Remove(tmpPath)
			fmt.Fprintf(a.err, "Không cấp quyền thực thi cho bản cập nhật: %v\n", err)
			return 1
		}
		if err := os.Rename(tmpPath, a.exe); err != nil {
			_ = os.Remove(tmpPath)
			fmt.Fprintf(a.err, "Không thay được file SCLI: %v\n", err)
			return 1
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã cập nhật SCLI lên %s (SHA256 đã xác thực).", release.TagName)))
		return 0
	}

	bakPath := tmpPath + ".bak"
	if err := validateBatchPath(tmpPath, a.exe, bakPath); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintln(a.err, "Đường dẫn executable chứa ký tự không hợp lệ.")
		return 1
	}
	batPath := tmpPath + ".bat"
	if err := validateBatchPath(batPath); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintln(a.err, "Đường dẫn script cập nhật chứa ký tự không hợp lệ.")
		return 1
	}
	content := "@echo off\r\n" +
		"chcp 65001 >nul 2>&1\r\n" +
		"set \"TRIES=0\"\r\n" +
		":retry\r\n" +
		"ping -n 2 127.0.0.1 >nul\r\n" +
		"copy /y \"%SCLI_EXE%\" \"%SCLI_BAK%\" >nul 2>&1\r\n" +
		"move /y \"%SCLI_TMP%\" \"%SCLI_EXE%\" >nul 2>&1\r\n" +
		"if not errorlevel 1 goto ok\r\n" +
		"set /a TRIES+=1 >nul\r\n" +
		"if %TRIES% LSS 15 goto retry\r\n" +
		"if exist \"%SCLI_BAK%\" move /y \"%SCLI_BAK%\" \"%SCLI_EXE%\" >nul 2>&1\r\n" +
		"del /q /f \"%SCLI_TMP%\" >nul 2>&1\r\n" +
		"goto done\r\n" +
		":ok\r\n" +
		"del /q /f \"%SCLI_BAK%\" >nul 2>&1\r\n" +
		":done\r\n" +
		"del \"%~f0\" >nul 2>&1\r\n"
	if err := os.WriteFile(batPath, []byte(content), 0o600); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintf(a.err, "Không tạo được script cập nhật: %v\n", err)
		return 1
	}
	if err := startWindowsHiddenBatchWithEnv(batPath, map[string]string{
		"SCLI_EXE": a.exe,
		"SCLI_TMP": tmpPath,
		"SCLI_BAK": bakPath,
	}); err != nil {
		_ = os.Remove(tmpPath)
		_ = os.Remove(batPath)
		fmt.Fprintf(a.err, "Không khởi chạy được trình cập nhật: %v\n", err)
		return 1
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã xác thực SHA256. Đang cập nhật SCLI lên %s sau khi tiến trình thoát.", release.TagName)))
	return 0
}

func (a *app) privateDirsForUninstall() []string {
	seen := map[string]bool{}
	var dirs []string
	add := func(dir string) {
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		key := normalizeDirForCompare(clean)
		if seen[key] {
			return
		}
		if info, err := os.Stat(clean); err == nil && info.IsDir() {
			seen[key] = true
			dirs = append(dirs, clean)
		}
	}
	if privPath, ok := a.privatePath(); ok {
		add(filepath.Dir(privPath))
	}
	add(filepath.Join(filepath.Dir(a.publicPath()), ".scli"))
	add(filepath.Join(a.cwd, ".scli"))
	return dirs
}

func isFilesystemRoot(dir string) bool {
	clean := filepath.Clean(dir)
	return clean == "" || clean == "." || filepath.Dir(clean) == clean
}

func safeDirPrefix(dir string) string {
	norm := strings.TrimRight(normalizeDirForCompare(dir), string(filepath.Separator))
	return norm + string(filepath.Separator)
}

func (a *app) uninstall(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("uninstall")
		return 0
	}
	assumeYes := false
	removeAll := false
	for _, arg := range args {
		switch arg {
		case "-y", "--yes":
			assumeYes = true
		case "-a", "--all":
			removeAll = true
		default:
			fmt.Fprintln(a.err, "Cú pháp: scli uninstall [-y|--yes] [-a|--all]")
			return 2
		}
	}

	if strings.TrimSpace(a.exe) == "" {
		fmt.Fprintln(a.err, "Không xác định được đường dẫn executable SCLI.")
		return 1
	}

	publicPath := a.publicPath()
	logPath := filepath.Join(filepath.Dir(publicPath), "log.txt")
	var privDirs []string
	if removeAll {
		privDirs = a.privateDirsForUninstall()
	}

	if !assumeYes {
		if removeAll {
			fmt.Fprintln(a.err, "Bạn có chắc muốn gỡ toàn bộ SCLI khỏi máy (gồm binary, public.toml, log.txt)?")
			if len(privDirs) > 0 {
				fmt.Fprintln(a.err, "Các thư mục .scli private sẽ bị xóa:")
				for _, d := range privDirs {
					fmt.Fprintf(a.err, "  - %s\n", d)
				}
			}
			fmt.Fprint(a.err, "Xác nhận gỡ? (y/N): ")
		} else {
			fmt.Fprint(a.err, "Bạn có chắc muốn gỡ SCLI khỏi máy? Các file public.toml và log.txt cạnh binary sẽ bị xóa. (y/N): ")
		}
		answer, _ := a.in.ReadString('\n')
		if !isYes(answer) {
			fmt.Fprintln(a.out, "Đã hủy gỡ cài đặt.")
			return 0
		}
	}

	if runtime.GOOS == "windows" {
		batPath := filepath.Join(filepath.Dir(a.exe), ".scli-uninstall-"+strconv.FormatInt(time.Now().UnixNano(), 10)+".bat")
		backups := logBackupPaths(logPath)
		pathsToCheck := []string{a.exe, publicPath, logPath, logPath + ".lock", batPath}
		pathsToCheck = append(pathsToCheck, backups...)
		for _, d := range privDirs {
			privLog := filepath.Join(d, "log.txt")
			pathsToCheck = append(pathsToCheck, d, filepath.Join(d, "private.toml"), privLog, privLog+".lock")
			pathsToCheck = append(pathsToCheck, logBackupPaths(privLog)...)
		}
		if err := validateBatchPath(pathsToCheck...); err != nil {
			fmt.Fprintln(a.err, "Đường dẫn chứa ký tự không hợp lệ; chưa thay đổi dữ liệu nào.")
			return 1
		}

		envVars := map[string]string{
			"SCLI_U_EXE":  a.exe,
			"SCLI_U_PUB":  publicPath,
			"SCLI_U_LOG":  logPath,
			"SCLI_U_LOCK": logPath + ".lock",
		}
		var sb strings.Builder
		sb.WriteString("@echo off\r\n")
		sb.WriteString("chcp 65001 >nul 2>&1\r\n")
		sb.WriteString("set \"TRIES=0\"\r\n")
		sb.WriteString(":retry\r\n")
		sb.WriteString("ping -n 2 127.0.0.1 >nul\r\n")
		sb.WriteString("del /q /f \"%SCLI_U_EXE%\" >nul 2>&1\r\n")
		sb.WriteString("if not exist \"%SCLI_U_EXE%\" goto del_rest\r\n")
		sb.WriteString("set /a TRIES+=1 >nul\r\n")
		sb.WriteString("if %TRIES% LSS 15 goto retry\r\n")
		sb.WriteString(":del_rest\r\n")
		sb.WriteString("del /q /f \"%SCLI_U_PUB%\" >nul 2>&1\r\n")
		sb.WriteString("del /q /f \"%SCLI_U_LOG%\" >nul 2>&1\r\n")
		sb.WriteString("del /q /f \"%SCLI_U_LOCK%\" >nul 2>&1\r\n")
		for idx, bp := range backups {
			key := fmt.Sprintf("SCLI_U_BK_%d", idx)
			envVars[key] = bp
			sb.WriteString("del /q /f \"%" + key + "%\" >nul 2>&1\r\n")
		}
		exeResolved := filepath.Clean(a.exe)
		if r, err := filepath.EvalSymlinks(exeResolved); err == nil {
			exeResolved = r
		}
		exeClean := normalizeDirForCompare(exeResolved)
		for idx, dir := range privDirs {
			if isFilesystemRoot(dir) {
				continue
			}
			dirCheck := dir
			if r, err := filepath.EvalSymlinks(dirCheck); err == nil {
				dirCheck = r
			}
			if isFilesystemRoot(dirCheck) {
				continue
			}
			dirPrefix := safeDirPrefix(dirCheck)
			if strings.HasPrefix(exeClean, dirPrefix) {
				privLog := filepath.Join(dir, "log.txt")
				kDict := fmt.Sprintf("SCLI_U_PD_%d", idx)
				kLog := fmt.Sprintf("SCLI_U_PL_%d", idx)
				kLock := fmt.Sprintf("SCLI_U_PLK_%d", idx)
				envVars[kDict] = filepath.Join(dir, "private.toml")
				envVars[kLog] = privLog
				envVars[kLock] = privLog + ".lock"
				sb.WriteString("del /q /f \"%" + kDict + "%\" >nul 2>&1\r\n")
				sb.WriteString("del /q /f \"%" + kLog + "%\" >nul 2>&1\r\n")
				sb.WriteString("del /q /f \"%" + kLock + "%\" >nul 2>&1\r\n")
				for j, pbp := range logBackupPaths(privLog) {
					kPB := fmt.Sprintf("SCLI_U_PB_%d_%d", idx, j)
					envVars[kPB] = pbp
					sb.WriteString("del /q /f \"%" + kPB + "%\" >nul 2>&1\r\n")
				}
				continue
			}
			kDir := fmt.Sprintf("SCLI_U_DIR_%d", idx)
			envVars[kDir] = dir
			sb.WriteString("rmdir /s /q \"%" + kDir + "%\" >nul 2>&1\r\n")
		}
		sb.WriteString("del \"%~f0\" >nul 2>&1\r\n")

		if err := os.WriteFile(batPath, []byte(sb.String()), 0o600); err != nil {
			fmt.Fprintf(a.err, "Không tạo được script gỡ cài đặt (chưa xóa file hay PATH): %v\n", err)
			return 1
		}
		if err := startWindowsHiddenBatchWithEnv(batPath, envVars); err != nil {
			_ = os.Remove(batPath)
			fmt.Fprintf(a.err, "Không khởi chạy được trình gỡ cài đặt (chưa xóa file hay PATH): %v\n", err)
			return 1
		}
		if err := a.updateWindowsUserPath(filepath.Dir(a.exe), true); err != nil {
			fmt.Fprintf(a.err, "Cảnh báo (gỡ một phần): đã lên lịch xóa file SCLI nhưng chưa xóa được khỏi PATH người dùng: %v\n", err)
			return 1
		}
		fmt.Fprintln(a.out, "SCLI sẽ được gỡ sau khi tiến trình hiện tại thoát.")
		return 0
	}

	// Resolve symlink target BEFORE deleting a.exe so EvalSymlinks succeeds.
	exeResolved := filepath.Clean(a.exe)
	if r, err := filepath.EvalSymlinks(exeResolved); err == nil {
		exeResolved = r
	}
	exeClean := normalizeDirForCompare(exeResolved)

	var failed []string
	removeIfExists := func(path string) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			failed = append(failed, fmt.Sprintf("%s: %v", path, err))
		}
	}
	for _, bp := range logBackupPaths(logPath) {
		removeIfExists(bp)
	}
	removeIfExists(logPath)
	removeIfExists(logPath + ".lock")
	removeIfExists(publicPath)
	removeIfExists(a.exe)
	if removeAll {
		for _, dir := range privDirs {
			if isFilesystemRoot(dir) {
				continue
			}
			dirCheck := dir
			if r, err := filepath.EvalSymlinks(dirCheck); err == nil {
				dirCheck = r
			}
			if isFilesystemRoot(dirCheck) {
				continue
			}
			dirPrefix := safeDirPrefix(dirCheck)
			if strings.HasPrefix(exeClean, dirPrefix) {
				privLog := filepath.Join(dir, "log.txt")
				for _, pbp := range logBackupPaths(privLog) {
					removeIfExists(pbp)
				}
				removeIfExists(privLog)
				removeIfExists(privLog + ".lock")
				removeIfExists(filepath.Join(dir, "private.toml"))
				continue
			}
			if err := os.RemoveAll(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
				failed = append(failed, fmt.Sprintf("%s: %v", dir, err))
			}
		}
	}
	if len(failed) > 0 {
		fmt.Fprintln(a.err, "Gỡ cài đặt hoàn thành một phần; không xóa được:")
		for _, item := range failed {
			fmt.Fprintf(a.err, "  - %s\n", item)
		}
		return 1
	}
	fmt.Fprintln(a.out, "Đã gỡ SCLI khỏi máy.")
	return 0
}

type pathUpdateResult struct {
	AlreadyPresent bool
	Changed        bool
	Broadcasted    bool
}

func normalizeWinPathEntry(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `"`)
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if len(p) > 3 || (len(p) > 1 && p[1] != ':') {
		p = strings.TrimRight(p, `\/`)
	}
	if len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	return p
}

func mergePathEntries(raw, dir string, remove bool, expand func(string) string) (merged string, changed bool, alreadyPresent bool) {
	if expand == nil {
		expand = func(s string) string { return s }
	}
	canon := func(p string) string {
		n := normalizeWinPathEntry(expand(p))
		n = strings.ReplaceAll(n, "/", `\`)
		return strings.ToLower(n)
	}

	targetRaw := normalizeWinPathEntry(dir)
	targetKey := canon(targetRaw)

	seen := map[string]bool{}
	var entries []string
	for _, item := range strings.Split(raw, ";") {
		norm := normalizeWinPathEntry(item)
		if norm == "" {
			continue
		}
		key := canon(norm)
		if key == targetKey {
			alreadyPresent = true
			if remove {
				changed = true
				continue
			}
		}
		if seen[key] {
			changed = true
			continue
		}
		seen[key] = true
		entries = append(entries, norm)
	}

	if !remove && !alreadyPresent && targetRaw != "" {
		entries = append(entries, targetRaw)
		changed = true
	}

	merged = strings.Join(entries, ";")
	return merged, changed, alreadyPresent
}

func findShadowingBinary(exePath string) (found string, broken bool, shadowed bool) {
	cur := exePath
	if resolved, err := filepath.EvalSymlinks(cur); err == nil {
		cur = resolved
	}
	curNorm := normalizeDirForCompare(cur)

	names := []string{"scli"}
	if runtime.GOOS == "windows" {
		names = []string{"scli.exe", "scli.cmd", "scli.bat", "scli.com", "scli"}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		dir = strings.TrimSpace(strings.Trim(dir, `"`))
		if runtime.GOOS == "windows" {
			dir = expandWindowsEnvVars(dir)
		}
		if strings.TrimSpace(dir) == "" {
			continue
		}
		for _, name := range names {
			cand := filepath.Join(dir, name)
			info, err := os.Lstat(cand)
			if err != nil {
				continue
			}
			if info.IsDir() {
				continue
			}
			// Check whether candidate is a dangling symlink or resolves elsewhere.
			if info.Mode()&os.ModeSymlink != 0 {
				if resolved, evalErr := filepath.EvalSymlinks(cand); evalErr != nil {
					return cand, true, true
				} else if normalizeDirForCompare(resolved) == curNorm {
					return "", false, false
				} else {
					return cand, false, true
				}
			}
			if normalizeDirForCompare(cand) == curNorm {
				return "", false, false
			}
			return cand, false, true
		}
	}
	return "", false, false
}

func (a *app) installToPath(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("install")
		return 0
	}
	if len(args) != 0 {
		fmt.Fprintln(a.err, "Cú pháp: scli install")
		return 2
	}
	if runtime.GOOS != "windows" {
		fmt.Fprintln(a.err, "Lệnh install tự động thêm PATH hiện chỉ hỗ trợ Windows.")
		return 2
	}

	if strings.TrimSpace(a.exe) == "" {
		fmt.Fprintln(a.err, "Không xác định được đường dẫn executable SCLI.")
		return 1
	}
	dir := filepath.Dir(a.exe)
	if dir == "" || dir == "." || !filepath.IsAbs(dir) {
		fmt.Fprintf(a.err, "Đường dẫn executable không hợp lệ: %q\n", a.exe)
		return 1
	}
	res, err := a.updateWindowsUserPathDetailed(dir, false)
	if err != nil {
		fmt.Fprintf(a.err, "Không thêm SCLI vào PATH người dùng: %v\n", err)
		return 1
	}

	publicPath := a.publicPath()
	defaultPublic := "# Public shortcuts — dùng chung cho mọi project.\nhello = 'echo \"Xin chao, day la scli!\"'\ncheck = 'go test ./...'\n"
	if f, err := os.OpenFile(publicPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
		_, wErr := f.WriteString(defaultPublic)
		cErr := f.Close()
		if wErr != nil || cErr != nil {
			_ = os.Remove(publicPath)
			fmt.Fprintln(a.err, "Không tạo được public.toml.")
			return 1
		}
	} else if !errors.Is(err, os.ErrExist) {
		fmt.Fprintf(a.err, "Không kiểm tra được public.toml: %v\n", err)
		return 1
	}

	st := a.outStyle()
	if res.AlreadyPresent {
		fmt.Fprintf(a.out, "%s\n", st.green(fmt.Sprintf("%s đã có sẵn trong PATH người dùng (đã xác minh Registry).", dir)))
	} else if res.Broadcasted {
		fmt.Fprintf(a.out, "%s\n", st.green(fmt.Sprintf("Đã thêm %s vào PATH người dùng (đã xác minh Registry & thông báo hệ thống).", dir)))
	} else {
		fmt.Fprintf(a.out, "%s\n", st.green(fmt.Sprintf("Đã thêm %s vào PATH người dùng (đã xác minh Registry; chưa gửi được thông báo hệ thống — hãy mở terminal mới).", dir)))
	}

	if other, broken, shadowed := findShadowingBinary(a.exe); shadowed {
		if broken {
			fmt.Fprintf(a.err, "%s\n", a.errStyle().yellow(fmt.Sprintf("Cảnh báo: tìm thấy symlink hỏng trong PATH: %s (sẽ chặn lệnh \"scli\"; hãy xóa file này hoặc gỡ bản cài cũ).", other)))
		} else {
			fmt.Fprintf(a.err, "%s\n", a.errStyle().yellow(fmt.Sprintf("Cảnh báo: lệnh \"scli\" trong PATH hiện đang trỏ tới %s (khác binary này: %s).", other, a.exe)))
		}
	}

	if !dirInPATH(dir) {
		shell, _, _ := detectShellWithSource()
		refreshCmd := formatRefreshPathCommand(shell, dir)
		fmt.Fprintf(a.out, "Để dùng \"scli\" ngay trong terminal hiện tại, chạy:\n  %s\nHoặc mở terminal mới.\n", refreshCmd)
	} else {
		fmt.Fprintln(a.out, "Bạn có thể chạy ngay: scli version")
	}
	return 0
}
