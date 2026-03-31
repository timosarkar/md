package main

import (
	"bytes"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"
	"github.com/yuin/goldmark"
)

var md goldmark.Markdown

func init() {
	md = goldmark.New()
}

type File struct {
	Name       string
	Content    template.HTML
	RawContent string
}

func renderMarkdown(content []byte) template.HTML {
	var buf bytes.Buffer
	if err := md.Convert(content, &buf); err != nil {
		return template.HTML(fmt.Sprintf("<p>Error rendering: %v</p>", err))
	}
	return template.HTML(buf.String())
}

func scanDir(dir string) ([]File, error) {
	var files []File
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		files = append(files, File{
			Name:       entry.Name(),
			Content:    renderMarkdown(content),
			RawContent: string(content),
		})
	}
	return files, nil
}

func renderPage(files []File) (string, error) {
	tmpl := `<!DOCTYPE html>
<html>
<head>
	<title>Markdown Viewer</title>
	<style>
		* { box-sizing: border-box; margin: 0; padding: 0; }
		body { font-family: Consolas, monospace; background: #fff; color: #000; }
		.sidebar { width: 200px; background: #f5f5f5; padding: 15px; border-right: 1px solid #ddd; height: 100vh; overflow-y: auto; position: fixed; }
		.sidebar h1 { font-size: 14px; margin-bottom: 15px; color: #333; }
		.sidebar ul { list-style: none; }
		.sidebar li { margin-bottom: 5px; }
		.sidebar a { color: #0066cc; text-decoration: none; font-size: 13px; display: block; padding: 4px 6px; }
		.sidebar a:hover { background: #e5e5e5; }
		.sidebar a.active { background: #0066cc; color: #fff; }
		#search { width: 100%; padding: 6px 8px; border: 1px solid #ddd; font-family: Consolas, monospace; font-size: 12px; margin-bottom: 10px; }
		#search:focus { outline: 1px solid #0066cc; }
		#search-results { display: none; margin-bottom: 10px; }
		#search-results.active { display: block; }
		#search-results .result { padding: 4px 6px; font-size: 12px; color: #666; cursor: pointer; }
		#search-results .result:hover { background: #e5e5e5; }
		#search-results .result .match { font-weight: bold; color: #000; }
		#file-list.hidden { display: none; }
		.content { margin-left: 200px; padding: 40px; max-width: 800px; }
		.content h1 { font-size: 24px; margin-bottom: 20px; border-bottom: 1px solid #ddd; padding-bottom: 10px; }
		.content pre { background: #f5f5f5; padding: 10px; overflow-x: auto; margin: 15px 0; border: 1px solid #ddd; }
		.content code { font-family: Consolas, monospace; font-size: 13px; }
		.content pre code { background: none; padding: 0; border: none; }
		.content p { margin: 12px 0; line-height: 1.6; }
		.content ul, .content ol { margin: 12px 0; padding-left: 25px; }
		.content li { margin: 6px 0; line-height: 1.5; }
		.content blockquote { border-left: 3px solid #ccc; padding-left: 15px; margin: 15px 0; color: #666; }
		.content a { color: #0066cc; }
		.content img { max-width: 100%; }
		.content table { width: 100%; border-collapse: collapse; margin: 15px 0; }
		.content th, .content td { border: 1px solid #ddd; padding: 8px; text-align: left; }
		.content th { background: #f5f5f5; }
		.status { position: fixed; bottom: 15px; right: 15px; font-size: 11px; color: #999; }
	</style>
</head>
<body>
	<div class="sidebar">
		<h1>{{.DirName}}</h1>
		<input type="text" id="search" placeholder="Search..." autocomplete="off">
		<div id="search-results"></div>
		<ul id="file-list">
		{{range .Files}}
			<li><a href="#" data-file="{{.Name}}">{{.Name}}</a></li>
		{{end}}
		</ul>
	</div>
	<div class="content" id="content"></div>
	<div class="status">Watching for changes</div>
	<script>
		var files = [
		{{range .Files}}
			{ name: "{{.Name}}", content: {{.Content}}, raw: {{.RawContent}} },
		{{end}}
		];

		var contentEl = document.getElementById('content');
		var searchEl = document.getElementById('search');
		var searchResultsEl = document.getElementById('search-results');
		var fileListEl = document.getElementById('file-list');

		function showFile(name) {
			var file = files.find(function(f) { return f.name === name; });
			if (!file) return;
			contentEl.innerHTML = '<h1>' + file.name + '</h1>' + file.content;
			document.querySelectorAll('.sidebar a').forEach(function(a) {
				a.classList.toggle('active', a.dataset.file === name);
			});
			history.pushState(null, '', '?f=' + encodeURIComponent(name));
			searchEl.value = '';
			searchResultsEl.classList.remove('active');
			fileListEl.classList.remove('hidden');
		}

		function search(query) {
			if (query.length < 2) {
				searchResultsEl.classList.remove('active');
				fileListEl.classList.remove('hidden');
				return;
			}
			query = query.toLowerCase();
			var results = [];
			files.forEach(function(f) {
				var idx = f.raw.toLowerCase().indexOf(query);
				if (idx !== -1) {
					var start = Math.max(0, idx - 30);
					var end = Math.min(f.raw.length, idx + query.length + 30);
					var excerpt = (start > 0 ? '...' : '') + f.raw.substring(start, end).replace(/\n/g, ' ') + (end < f.raw.length ? '...' : '');
					results.push({ name: f.name, excerpt: excerpt, query: query });
				}
			});
			results.sort(function(a, b) {
				var aIdx = a.excerpt.toLowerCase().indexOf(query);
				var bIdx = b.excerpt.toLowerCase().indexOf(query);
				return aIdx - bIdx;
			});
			results = results.slice(0, 10);
			searchResultsEl.innerHTML = results.map(function(r) {
				var highlighted = r.excerpt.replace(new RegExp('(' + r.query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + ')', 'gi'), '<span class="match">$1</span>');
				return '<div class="result" data-file="' + r.name + '">' + r.name + '<br><small>' + highlighted + '</small></div>';
			}).join('');
			searchResultsEl.classList.add('active');
			fileListEl.classList.add('hidden');
		}

		searchEl.addEventListener('input', function() {
			search(searchEl.value);
		});

		searchResultsEl.addEventListener('click', function(e) {
			var result = e.target.closest('.result');
			if (result) {
				showFile(result.dataset.file);
			}
		});

		function showFile(name) {
			var file = files.find(function(f) { return f.name === name; });
			if (!file) return;
			contentEl.innerHTML = '<h1>' + file.name + '</h1>' + file.content;
			document.querySelectorAll('.sidebar a').forEach(function(a) {
				a.classList.toggle('active', a.dataset.file === name);
			});
			history.pushState(null, '', '?f=' + encodeURIComponent(name));
		}

		document.querySelectorAll('.sidebar a').forEach(function(a) {
			a.addEventListener('click', function(e) {
				e.preventDefault();
				showFile(a.dataset.file);
			});
		});

		var initial = new URLSearchParams(window.location.search).get('f') || files[0].name;
		showFile(initial);

		setInterval(function() {
			fetch('/api/reload?t=' + Date.now()).then(function(r) { return r.json(); }).then(function(d) {
				if (d.reloaded) location.reload();
			});
		}, 2000);
	</script>
</body>
</html>`

	t, err := template.New("page").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	data := struct {
		Files   []File
		DirName string
	}{Files: files, DirName: filepath.Base(os.Getenv("MD_DIR"))}
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: md <directory>")
		os.Exit(1)
	}

	dir := os.Args[1]
	dir, err := filepath.Abs(dir)
	if err != nil {
		log.Fatal(err)
	}

	os.Setenv("MD_DIR", dir)

	files, err := scanDir(dir)
	if err != nil {
		log.Fatal(err)
	}

	pageHTML, err := renderPage(files)
	if err != nil {
		log.Fatal(err)
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Fatal(err)
	}
	defer watcher.Close()

	watcher.Add(dir)

	reloaded := false

	go func() {
		for {
			select {
			case event := <-watcher.Events:
				if event.Has(fsnotify.Write) && strings.HasSuffix(event.Name, ".md") {
					reloaded = true
				}
			case err := <-watcher.Errors:
				log.Printf("Watch error: %v", err)
			}
		}
	}()

	http.HandleFunc("/api/reload", func(w http.ResponseWriter, r *http.Request) {
		if reloaded {
			reloaded = false
			w.Write([]byte(`{"reloaded":true}`))
		} else {
			w.Write([]byte(`{"reloaded":false}`))
		}
	})

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(pageHTML))
	})

	addr := ":8080"
	fmt.Printf("Markdown viewer: http://localhost%s\n", addr)
	fmt.Printf("Watching: %s\n", dir)
	log.Fatal(http.ListenAndServe(addr, nil))
}
