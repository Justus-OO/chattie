package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

var ErrPDFBrowserUnavailable = errors.New("PDF browser unavailable")

const pdfBrowserStartupTimeout = 15 * time.Second
const pdfGenerationTimeout = 45 * time.Second

var pdfBrowser struct {
	sync.Mutex
	allocatorContext context.Context
	cancelAllocator  context.CancelFunc
	browserContext   context.Context
	cancelBrowser    context.CancelFunc
}

var pdfGenerationMu sync.Mutex

// StartPDFBrowser warms a shared headless Chrome instance for all PDF requests.
func StartPDFBrowser() error {
	pdfBrowser.Lock()
	defer pdfBrowser.Unlock()
	if pdfBrowser.browserContext != nil && pdfBrowser.browserContext.Err() == nil {
		return nil
	}
	stopPDFBrowserLocked()

	startedAt := time.Now()
	chromePath, err := resolveChromeExecutable()
	if err != nil {
		log.Printf("[PDF] Chrome executable resolution failed: %v", err)
		return err
	}

	var chromeOutput bytes.Buffer
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts,
		chromedp.ExecPath(chromePath),
		chromedp.CombinedOutput(&chromeOutput),
		chromedp.Flag("headless", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-extensions", true),
		chromedp.Flag("hide-scrollbars", true),
		chromedp.Flag("disable-translate", true),
	)

	allocatorContext, cancelAllocator := chromedp.NewExecAllocator(context.Background(), opts...)
	browserContext, cancelBrowser := chromedp.NewContext(allocatorContext)
	startupContext, cancelStartup := context.WithTimeout(browserContext, pdfBrowserStartupTimeout)
	err = chromedp.Run(startupContext)
	cancelStartup()
	if err != nil {
		cancelBrowser()
		cancelAllocator()
		log.Printf("[PDF] Chrome startup failed elapsed=%s error=%v", time.Since(startedAt), err)
		return fmt.Errorf("start shared PDF browser: %w; Chrome output: %s", err, chromeOutput.String())
	}

	pdfBrowser.allocatorContext = allocatorContext
	pdfBrowser.cancelAllocator = cancelAllocator
	pdfBrowser.browserContext = browserContext
	pdfBrowser.cancelBrowser = cancelBrowser
	log.Printf("[PDF] shared Chrome browser started elapsed=%s", time.Since(startedAt))
	monitorPDFBrowser(browserContext, startedAt)
	return nil
}

// StopPDFBrowser releases the shared browser during server shutdown.
func StopPDFBrowser() {
	pdfGenerationMu.Lock()
	defer pdfGenerationMu.Unlock()
	pdfBrowser.Lock()
	defer pdfBrowser.Unlock()
	stopPDFBrowserLocked()
}

func stopPDFBrowserLocked() {
	if pdfBrowser.cancelBrowser != nil {
		pdfBrowser.cancelBrowser()
	}
	if pdfBrowser.cancelAllocator != nil {
		pdfBrowser.cancelAllocator()
	}
	pdfBrowser.allocatorContext = nil
	pdfBrowser.cancelAllocator = nil
	pdfBrowser.browserContext = nil
	pdfBrowser.cancelBrowser = nil
}

// GeneratePDF renders raw HTML in a fresh tab on the shared headless Chrome instance.
func GeneratePDF(htmlContent string) ([]byte, error) {
	if len(htmlContent) == 0 {
		return nil, fmt.Errorf("PDF template output is empty")
	}
	if len(htmlContent) > 10<<20 {
		return nil, fmt.Errorf("PDF template output exceeds 10 MB")
	}
	pdfGenerationMu.Lock()
	defer pdfGenerationMu.Unlock()

	startedAt := time.Now()
	if err := StartPDFBrowser(); err != nil {
		log.Printf("[PDF] generation aborted before render elapsed=%s error=%v", time.Since(startedAt), err)
		return nil, err
	}

	pdfBuffer, browserContext, err := generatePDFWithBrowser(htmlContent, 1)
	if err != nil && (errors.Is(err, context.Canceled) || browserContext == nil || browserContext.Err() != nil) {
		log.Printf("[PDF] render attempt=1 canceled; restarting shared browser browser_context_error=%v error=%v", contextError(browserContext), err)
		resetPDFBrowser(browserContext)
		if restartErr := StartPDFBrowser(); restartErr != nil {
			log.Printf("[PDF] browser recovery failed elapsed=%s error=%v", time.Since(startedAt), restartErr)
			return nil, fmt.Errorf("restart shared PDF browser after cancellation: %w", restartErr)
		}
		pdfBuffer, _, err = generatePDFWithBrowser(htmlContent, 2)
	}
	if err != nil {
		log.Printf("[PDF] generation failed elapsed=%s error=%v", time.Since(startedAt), err)
		return nil, err
	}
	if len(pdfBuffer) == 0 {
		log.Printf("[PDF] generation produced an empty document elapsed=%s", time.Since(startedAt))
		return nil, fmt.Errorf("PDF generation resulted in empty buffer")
	}
	log.Printf("[PDF] generation completed elapsed=%s pdf_bytes=%d", time.Since(startedAt), len(pdfBuffer))
	return pdfBuffer, nil
}

func generatePDFWithBrowser(htmlContent string, attempt int) ([]byte, context.Context, error) {
	pdfBrowser.Lock()
	browserContext := pdfBrowser.browserContext
	pdfBrowser.Unlock()
	if browserContext == nil || browserContext.Err() != nil {
		log.Printf("[PDF] render attempt=%d unavailable browser_context_error=%v", attempt, contextError(browserContext))
		return nil, browserContext, fmt.Errorf("shared PDF browser context is unavailable: %w", context.Canceled)
	}

	taskCtx, taskCancel := chromedp.NewContext(browserContext)
	defer taskCancel()
	taskCtx, timeoutCancel := context.WithTimeout(taskCtx, pdfGenerationTimeout)
	defer timeoutCancel()

	var pdfBuffer []byte

	// Encode HTML into a data URI so rendering does not depend on remote assets or navigation.
	encodedHTML := base64.StdEncoding.EncodeToString([]byte(htmlContent))
	dataURL := fmt.Sprintf("data:text/html;base64,%s", encodedHTML)

	stages := []struct {
		name   string
		action chromedp.Action
	}{
		{name: "navigate", action: chromedp.Navigate(dataURL)},
		{name: "wait_for_body", action: chromedp.WaitReady("body", chromedp.ByQuery)},
		{name: "print_to_pdf", action: chromedp.ActionFunc(func(ctx context.Context) error {
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithMarginTop(0.5).
				WithMarginBottom(0.5).
				WithMarginLeft(0.5).
				WithMarginRight(0.5).
				WithScale(1.0).
				Do(ctx)
			if err != nil {
				return fmt.Errorf("chromedp print to pdf failed: %w", err)
			}
			pdfBuffer = buf
			return nil
		})},
	}
	for _, stage := range stages {
		stageStartedAt := time.Now()
		err := chromedp.Run(taskCtx, stage.action)
		if err != nil {
			log.Printf("[PDF] render attempt=%d stage=%s failed elapsed=%s task_context_error=%v browser_context_error=%v error=%v",
				attempt, stage.name, time.Since(stageStartedAt), contextError(taskCtx), contextError(browserContext), err)
			return nil, browserContext, fmt.Errorf("pdf generation pipeline failed at %s: %w", stage.name, err)
		}
		log.Printf("[PDF] render attempt=%d stage=%s completed elapsed=%s", attempt, stage.name, time.Since(stageStartedAt))
	}
	return pdfBuffer, browserContext, nil
}

func monitorPDFBrowser(browserContext context.Context, startedAt time.Time) {
	chrome := chromedp.FromContext(browserContext).Browser
	if chrome == nil {
		log.Printf("[PDF] shared Chrome browser started without a browser handle")
		return
	}
	go func() {
		select {
		case <-chrome.LostConnection:
			if browserContext.Err() == nil {
				log.Printf("[PDF] Chrome DevTools connection lost uptime=%s", time.Since(startedAt))
			}
		case <-browserContext.Done():
		}
	}()
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func resetPDFBrowser(browserContext context.Context) {
	pdfBrowser.Lock()
	defer pdfBrowser.Unlock()
	if browserContext == nil || pdfBrowser.browserContext == browserContext {
		stopPDFBrowserLocked()
	}
}

func resolveChromeExecutable() (string, error) {
	for _, key := range []string{"CHROME_BIN", "CHROME_PATH"} {
		configuredPath := os.Getenv(key)
		if configuredPath == "" {
			continue
		}
		path, err := exec.LookPath(configuredPath)
		if err != nil {
			return "", fmt.Errorf("%w: %s points to an unavailable executable: %v", ErrPDFBrowserUnavailable, key, err)
		}
		return path, nil
	}

	for _, candidate := range []string{
		"chrome", "chrome.exe", "chromium", "chromium-browser",
		"google-chrome", "google-chrome-stable", "google-chrome-beta",
		"google-chrome-unstable", "headless_shell", "headless-shell",
	} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, nil
		}
	}

	locations := []string{
		"/usr/bin/google-chrome",
		"/usr/local/bin/chrome",
		"/snap/bin/chromium",
	}
	if runtime.GOOS == "windows" {
		locations = append(locations,
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local", "Chromium", "Application", "chrome.exe"),
		)
	} else if runtime.GOOS == "darwin" {
		locations = append(locations,
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		)
	}
	for _, location := range locations {
		if info, err := os.Stat(location); err == nil && !info.IsDir() {
			return location, nil
		}
	}

	return "", fmt.Errorf("%w: install Chrome or Chromium, or set CHROME_BIN to its executable path", ErrPDFBrowserUnavailable)
}
