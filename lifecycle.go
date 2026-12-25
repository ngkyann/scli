package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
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

func (a *app) getHTTPClient() *http.Client {
	if a.httpClient != nil {
		return a.httpClient
	}
	return &http.Client{Timeout: 45 * time.Second}
}

func (a *app) getReleaseAPIBase() string {
	if base := strings.TrimRight(strings.TrimSpace(a.releaseAPIBase), "/"); base != "" {
		return base
	}
	return "https://api.github.com"
}

func repositoryOwnerName(value string) (string, bool) {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, "/")
	value = strings.TrimSuffix(value, ".git")
	value = strings.TrimPrefix(value, "https://github.com/")
	value = strings.TrimPrefix(value, "http://github.com/")
	value = strings.TrimPrefix(value, "git@github.com:")
	if value == "" || strings.Contains(value, " ") || strings.Count(value, "/") != 1 {
		return "", false
	}
	return value, true
}

type semver struct {
	major int
	minor int
	patch int
	pre   string
}

func parseSemver(s string) (semver, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(s, "v"))
	if s == "" {
		return semver{}, false
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var pre string
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre = s[i+1:]
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || min < 0 || pat < 0 {
		return semver{}, false
	}
	return semver{major: maj, minor: min, patch: pat, pre: pre}, true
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
	if a.pre == b.pre {
		return 0, true
	}
	if a.pre == "" {
		return 1, true
	}
	if b.pre == "" {
		return -1, true
	}
	if a.pre < b.pre {
		return -1, true
	}
	return 1, true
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
		name := strings.TrimPrefix(fields[1], "*")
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

func (a *app) newGitHubRequest(url, accept string) (*http.Request, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", "scli-updater/"+appVersion)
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
	if repoURL == "" {
		repoURL = strings.TrimSpace(os.Getenv("SCLI_REPOSITORY"))
	}
	if repoURL == "" {
		repoURL = strings.TrimSpace(appRepository)
	}
	repo, ok := repositoryOwnerName(repoURL)
	if !ok {
		fmt.Fprintln(a.err, "Binary này chưa được liên kết với GitHub repository. Hãy cài binary từ GitHub Releases hoặc build trong repository có remote origin.")
		return 2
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

	latest := strings.TrimPrefix(release.TagName, "v")
	current := strings.TrimPrefix(appVersion, "v")
	if cmp, ok := compareSemver(latest, current); ok {
		if cmp == 0 {
			fmt.Fprintf(a.out, "SCLI đã ở phiên bản mới nhất (%s).\n", appVersion)
			return 0
		}
		if cmp < 0 {
			fmt.Fprintf(a.out, "Phiên bản hiện tại (%s) mới hơn release mới nhất (%s); không hạ cấp.\n", appVersion, release.TagName)
			return 0
		}
	} else if latest == current {
		fmt.Fprintf(a.out, "SCLI đã ở phiên bản mới nhất (%s).\n", appVersion)
		return 0
	}

	if checkOnly {
		fmt.Fprintf(a.out, "Có bản cập nhật mới: %s -> %s\nChạy \"scli update\" để cập nhật.\n", appVersion, release.TagName)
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
	csData, csReadErr := io.ReadAll(io.LimitReader(csResp.Body, maxMetadataBytes))
	_ = csResp.Body.Close()
	if csResp.StatusCode != http.StatusOK || csReadErr != nil {
		fmt.Fprintf(a.err, "Tải checksums.txt thất bại (HTTP %d).\n", csResp.StatusCode)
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
	if downloadResp.StatusCode != http.StatusOK {
		fmt.Fprintf(a.err, "Tải bản cập nhật thất bại: HTTP %d.\n", downloadResp.StatusCode)
		return 1
	}

	tmp, err := os.CreateTemp(filepath.Dir(a.exe), ".scli-update-*")
	if err != nil {
		fmt.Fprintf(a.err, "Không tạo được file tạm: %v\n", err)
		return 1
	}
	tmpPath := tmp.Name()
	n, copyErr := io.Copy(tmp, io.LimitReader(downloadResp.Body, maxBinaryBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil || n > maxBinaryBytes {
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
		_ = os.Chmod(tmpPath, 0o755)
		if err := os.Rename(tmpPath, a.exe); err != nil {
			_ = os.Remove(tmpPath)
			fmt.Fprintf(a.err, "Không thay được file SCLI: %v\n", err)
			return 1
		}
		fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã cập nhật SCLI lên %s (SHA256 đã xác thực).", release.TagName)))
		return 0
	}

	if strings.ContainsAny(tmpPath+a.exe, `"`) {
		_ = os.Remove(tmpPath)
		fmt.Fprintln(a.err, "Đường dẫn executable chứa ký tự không hợp lệ.")
		return 1
	}
	batPath := tmpPath + ".bat"
	content := "@echo off\r\n" +
		"timeout /t 2 /nobreak >nul\r\n" +
		"move /y \"" + escapeBatchPath(tmpPath) + "\" \"" + escapeBatchPath(a.exe) + "\" >nul\r\n" +
		"del \"%~f0\"\r\n"
	if err := os.WriteFile(batPath, []byte(content), 0o600); err != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintf(a.err, "Không tạo được script cập nhật: %v\n", err)
		return 1
	}
	cmd := exec.Command("cmd.exe", "/c", "start", "", "/b", batPath)
	if err := cmd.Start(); err != nil {
		_ = os.Remove(tmpPath)
		_ = os.Remove(batPath)
		fmt.Fprintf(a.err, "Không khởi chạy được trình cập nhật: %v\n", err)
		return 1
	}
	fmt.Fprintf(a.out, "%s\n", a.outStyle().green(fmt.Sprintf("Đã xác thực SHA256. Đang cập nhật SCLI lên %s sau khi tiến trình thoát.", release.TagName)))
	return 0
}

func (a *app) uninstall(args []string) int {
	if hasHelpFlag(args) {
		a.printSubcommandHelp("uninstall")
		return 0
	}
	assumeYes := false
	for _, arg := range args {
		switch arg {
		case "-y", "--yes":
			assumeYes = true
		default:
			fmt.Fprintln(a.err, "Cú pháp: scli uninstall [-y|--yes]")
			return 2
		}
	}

	if !assumeYes {
		fmt.Fprint(a.err, "Bạn có chắc muốn gỡ SCLI khỏi máy? Các file public.toml và log.txt cạnh binary sẽ bị xóa. (y/N): ")
		answer, _ := a.in.ReadString('\n')
		if !isYes(answer) {
			fmt.Fprintln(a.out, "Đã hủy gỡ cài đặt.")
			return 0
		}
	}

	publicPath := a.publicPath()
	logPath := filepath.Join(filepath.Dir(publicPath), "log.txt")

	if runtime.GOOS == "windows" {
		if err := a.updateWindowsUserPath(filepath.Dir(a.exe), true); err != nil {
			fmt.Fprintf(a.err, "Cảnh báo: không xóa SCLI khỏi PATH người dùng: %v\n", err)
		}
		if strings.ContainsAny(a.exe+publicPath+logPath, `"`) {
			fmt.Fprintln(a.err, "Đường dẫn chứa ký tự không hợp lệ.")
			return 1
		}
		batPath := filepath.Join(filepath.Dir(a.exe), ".scli-uninstall-"+strconv.FormatInt(time.Now().UnixNano(), 10)+".bat")
		content := "@echo off\r\n" +
			"timeout /t 2 /nobreak >nul\r\n" +
			"del /q /f \"" + escapeBatchPath(a.exe) + "\" >nul 2>&1\r\n" +
			"del /q /f \"" + escapeBatchPath(publicPath) + "\" >nul 2>&1\r\n" +
			"del /q /f \"" + escapeBatchPath(logPath) + "\" >nul 2>&1\r\n" +
			"del \"%~f0\" >nul 2>&1\r\n"
		if err := os.WriteFile(batPath, []byte(content), 0o600); err != nil {
			fmt.Fprintf(a.err, "Không tạo được script gỡ cài đặt: %v\n", err)
			return 1
		}
		cmd := exec.Command("cmd.exe", "/c", "start", "", "/b", batPath)
		if err := cmd.Start(); err != nil {
			_ = os.Remove(batPath)
			fmt.Fprintf(a.err, "Không khởi chạy được trình gỡ cài đặt: %v\n", err)
			return 1
		}
		fmt.Fprintln(a.out, "SCLI sẽ được gỡ sau khi tiến trình hiện tại thoát.")
		return 0
	}

	removeIfExists := func(path string) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(a.err, "Cảnh báo: không xóa được %s: %v\n", path, err)
		}
	}
	removeIfExists(logPath)
	removeIfExists(publicPath)
	removeIfExists(a.exe)
	fmt.Fprintln(a.out, "Đã gỡ SCLI khỏi máy.")
	return 0
}

type pathUpdateResult struct {
	AlreadyPresent bool
	Changed        bool
	Broadcasted    bool
}

func powershellQuote(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func normalizeWinPathEntry(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `"`)
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	// Preserve trailing backslash on drive roots like "C:\".
	if len(p) > 3 || (len(p) > 1 && p[1] != ':') {
		p = strings.TrimRight(p, `\/`)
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
		if dir == "" {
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

	dir := filepath.Dir(a.exe)
	res, err := a.updateWindowsUserPathDetailed(dir, false)
	if err != nil {
		fmt.Fprintf(a.err, "Không thêm SCLI vào PATH người dùng: %v\n", err)
		return 1
	}

	publicPath := a.publicPath()
	if _, err := os.Stat(publicPath); errors.Is(err, os.ErrNotExist) {
		defaultPublic := "# Public shortcuts — dùng chung cho mọi project.\nhello = 'echo Xin chao, day la scli!'\ncheck = 'go test ./...'\n"
		if err := os.WriteFile(publicPath, []byte(defaultPublic), 0o644); err != nil {
			fmt.Fprintf(a.err, "Không tạo được public.toml: %v\n", err)
			return 1
		}
	} else if err != nil {
		fmt.Fprintf(a.err, "Không kiểm tra được public.toml: %v\n", err)
		return 1
	}

	st := a.outStyle()
	if res.AlreadyPresent {
		fmt.Fprintf(a.out, "%s\n", st.green(fmt.Sprintf("%s đã có sẵn trong PATH người dùng (đã xác minh Registry).", dir)))
	} else {
		fmt.Fprintf(a.out, "%s\n", st.green(fmt.Sprintf("Đã thêm %s vào PATH người dùng (đã xác minh Registry & thông báo hệ thống).", dir)))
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
