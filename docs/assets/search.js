---
---
/* Build the search index from the same Markdown as the documentation. */
const pages = [
  {% for doc in site.pages %}
    {% if doc.path contains '.md' %}
      {
        url: {{ doc.url | relative_url | jsonify }},
        text: {{ doc.content | markdownify | strip_html | normalize_whitespace | jsonify }}
      },
    {% endif %}
  {% endfor %}
];

const search = document.querySelector('.search');
const input = search.querySelector('input');
const results = document.querySelector('#results');

for (const page of pages) {
  page.title = document.querySelector('nav a[href="' + page.url + '"]')?.textContent || page.url;
}

function updateResults() {
  const query = input.value.toLowerCase().trim();
  results.replaceChildren();
  results.hidden = !query;
  if (!query) return;

  for (const page of pages) {
    const index = page.text.toLowerCase().indexOf(query);
    if (index < 0 && !page.title.toLowerCase().includes(query)) continue;

    const link = document.createElement('a');
    link.href = page.url;
    link.textContent = page.title;
    const snippet = document.createElement('small');
    const start = Math.max(0, index - 32);
    snippet.textContent = (start ? '…' : '') + page.text.slice(start, start + 110) + '…';
    link.append(snippet);
    results.append(link);
  }

  if (!results.childElementCount) {
    const message = document.createElement('p');
    message.textContent = 'No matching pages.';
    results.append(message);
  }
}

search.hidden = false;
input.addEventListener('input', updateResults);
input.addEventListener('focus', updateResults);
search.addEventListener('keydown', event => {
  if (event.key === 'Escape') {
    input.focus();
    results.hidden = true;
  } else if (event.key === 'Enter' && event.target === input && !results.hidden) {
    results.querySelector('a')?.click();
  }
});
search.addEventListener('focusout', event => {
  if (!search.contains(event.relatedTarget)) results.hidden = true;
});
