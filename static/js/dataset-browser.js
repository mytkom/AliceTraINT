(() => {
    const tree = document.getElementById('file-tree');
    const randomPanel = document.getElementById('random-panel');
    const randomToggle = document.getElementById('switch-to-random-button');
    const directoryToggle = document.getElementById('dataset-directory-toggle');
    const directoryPath = document.getElementById('dataset-directory-path');
    const panes = document.querySelector('.dataset-browser-panes');
    const tabs = panes.querySelectorAll('[data-pane]');
    const randomForm = document.getElementById('random-subset-form');
    const findForm = document.getElementById('find-aods-form');
    const findPath = document.getElementById('path-find');
    const draft = document.getElementById('dataset-browser-draft');
    const errors = document.getElementById('errors');
    const startFresh = document.getElementById('dataset-draft-start-fresh');
    const draftsURL = '/training-datasets/drafts';
    const pageURL = new URL(window.location.href);
    const resumeID = pageURL.searchParams.get('draft');
    const rowTemplate = document.getElementById('dataset-file-row');
    const submitForm = document.getElementById('submit-dataset-form');
    const available = makePane('available', 'file-list', 'select');
    const selected = makePane('selected', 'selected-files', 'remove');
    let busy = false;
    let submitting = false;

    function setDirectoryExpanded(expanded) {
        directoryToggle.setAttribute('aria-expanded', expanded);
    }

    directoryToggle.addEventListener('click', () => {
        setDirectoryExpanded(directoryToggle.getAttribute('aria-expanded') === 'false');
    });
    tree.addEventListener('htmx:afterSwap', event => {
        if (event.detail.target !== tree) return;
        const path = document.getElementById('tree-current-path')?.textContent.trim();
        if (!path) return;
        const previousPath = directoryPath.textContent;
        directoryPath.textContent = path;
        if (path !== previousPath || (!resumeID && !findPath.value)) findPath.value = path;
        if (path !== previousPath && !tree.querySelector('.dataset-directory-list')) {
            setDirectoryExpanded(false);
            if (directoryToggle.offsetWidth) directoryToggle.focus({ preventScroll: true });
        }
    });

    function showPane(name) {
        panes.dataset.activePane = name;
        for (const tab of tabs) tab.setAttribute('aria-pressed', tab.dataset.pane === name);
    }
    for (const tab of tabs) tab.addEventListener('click', () => showPane(tab.dataset.pane));

    function showRandomPanel(show) {
        randomPanel.hidden = !show;
        randomToggle.setAttribute('aria-expanded', show);
    }

    function makePane(name, listId, action) {
        const section = document.getElementById(name + '-pane');
        const list = document.getElementById(listId);
        const summary = document.getElementById(name + '-summary');
        const pager = section.querySelector('.dataset-file-pager');
        const previous = pager.querySelector('[data-step="-1"]');
        const next = pager.querySelector('[data-step="1"]');
        const label = pager.querySelector('span');
        const pane = { number: 1, count: 0 };

        pager.addEventListener('click', event => {
            const button = event.target.closest('button[data-step]');
            if (button) update('read', { [name + 'Page']: pane.number + Number(button.dataset.step) });
        });
        list.addEventListener('click', event => {
            const button = event.target.closest('.dataset-file-row');
            if (button) update('edit', { action, file: button.parentElement.dataset.path });
        });

        pane.render = (page, path, resetScroll) => {
            const oldTop = list.scrollTop;
            const focused = document.activeElement;
            const focusedRow = [...list.children].indexOf(focused.closest('li'));
            const rows = document.createDocumentFragment();
            for (const file of page.files) {
                const row = rowTemplate.content.cloneNode(true);
                const button = row.querySelector('button');
                const [nameLabel, sizeLabel] = button.children;
                const fileLabel = `${file.LHCPeriod}-${file.RunNumber}-${file.AODNumber}`;
                row.firstElementChild.dataset.path = file.Path;
                button.title = file.Path;
                button.setAttribute('aria-label', `${action === 'select' ? 'Select' : 'Remove'} ${fileLabel}`);
                nameLabel.textContent = fileLabel;
                sizeLabel.textContent = formatSize(file.Size);
                rows.append(row);
            }
            const summaryText = `${page.count.toLocaleString()} ${page.count === 1 ? 'file' : 'files'} · ${page.size}`;
            const text = path ? `${summaryText} in ${path}` : summaryText;
            if (summary.textContent !== text) summary.textContent = text;
            list.replaceChildren(rows);
            list.scrollTop = resetScroll || pane.number !== page.number ? 0 : oldTop;
            previous.disabled = page.number === 1;
            next.disabled = page.number === page.pages;
            pager.hidden = page.pages === 1;
            label.textContent = `${page.number} / ${page.pages}`;
            pane.number = page.number;
            pane.count = page.count;
            if (focusedRow !== -1) {
                const replacement = list.children[Math.min(focusedRow, list.children.length - 1)]?.firstElementChild;
                (replacement || focusTarget()).focus({ preventScroll: true });
            } else if ((focused === previous || focused === next) && (focused.disabled || pager.hidden)) {
                focusTarget().focus({ preventScroll: true });
            }
        };

        function focusTarget() {
            if (!pager.hidden) return previous.disabled ? next : previous;
            summary.tabIndex = -1;
            return summary;
        }
        return pane;
    }

    function formatSize(bytes) {
        const units = ['bytes', 'KB', 'MB', 'GB', 'TB'];
        let unit = 0;
        while (bytes >= 1024 && unit < units.length - 1) {
            bytes /= 1024;
            unit++;
        }
        return `${unit ? bytes.toFixed(2) : bytes} ${units[unit]}`;
    }

    function draftRequest(operation, values) {
        const id = draft.value || resumeID;
        const url = new URL(id ? draftsURL + '/' + encodeURIComponent(id) : draftsURL, location.origin);
        const pages = { availablePage: available.number, selectedPage: selected.number };
        const headers = { 'HX-Request': 'true' };
        if (operation === 'read') {
            url.search = new URLSearchParams({ ...pages, ...values });
            return [url, { headers }];
        }
        if (operation === 'edit') {
            url.pathname += '/selection';
            url.search = new URLSearchParams(pages);
            headers['Content-Type'] = 'application/json';
            return [url, { method: 'PATCH', headers, body: JSON.stringify(values) }];
        }
        const body = new URLSearchParams({ ...pages, ...values });
        if (id) {
            url.pathname += operation === 'search' ? '/search' : '/selection';
            return [url, { method: 'PUT', headers, body }];
        }
        body.set('initial', operation);
        return [url, { method: 'POST', headers, body }];
    }

    async function update(operation, values = {}) {
        if (busy || submitting || !startFresh.hidden) return;
        busy = true;
        errors.textContent = '';
        panes.setAttribute('aria-busy', 'true');
        const resuming = operation === 'read' && !draft.value;
        try {
            const response = await fetch(...draftRequest(operation, values));
            if (response.redirected) throw new Error('Your session ended. Sign in again to open your draft.');
            if (!response.ok) {
                if (response.status === 404 && (resumeID || draft.value)) startFresh.hidden = false;
                throw new Error(await response.text());
            }
            const result = await response.json();
            draft.value = result.draft;
            if (pageURL.searchParams.get('draft') !== result.draft) {
                pageURL.searchParams.set('draft', result.draft);
                history.replaceState(history.state, '', pageURL);
            }
            const newSearch = operation === 'search' || operation === 'subset';
            available.render(result.available, result.path, newSearch);
            selected.render(result.selected, '', operation === 'subset');
            tabs[1].textContent = `Selected (${selected.count.toLocaleString()})`;
            if (newSearch || resuming) {
                if (result.path) findPath.value = result.path;
                setDirectoryExpanded(false);
                showPane('available');
            }
            if (operation === 'subset') {
                showRandomPanel(false);
                randomToggle.focus({ preventScroll: true });
            }
        } catch (error) {
            errors.textContent = error.message || 'Could not load files. Try again.';
        } finally {
            busy = false;
            panes.setAttribute('aria-busy', 'false');
        }
    }

    randomToggle.addEventListener('click', () => {
        if (busy || submitting) return;
        showRandomPanel(randomPanel.hidden);
        if (!randomPanel.hidden) randomForm.elements.runCount.focus();
    });
    findForm.addEventListener('submit', event => {
        event.preventDefault();
        update('search', Object.fromEntries(new FormData(findForm)));
    });
    randomForm.addEventListener('submit', event => {
        event.preventDefault();
        if (busy || submitting || !findPath.reportValidity()) return;
        if (selected.count && !confirm('You already have files in Selected files. The random subset will replace them. Do you want to continue?')) return;
        update('subset', { ...Object.fromEntries(new FormData(randomForm)), path: findPath.value });
    });
    submitForm.addEventListener('htmx:beforeRequest', event => {
        if (busy || submitting || !startFresh.hidden) {
            event.preventDefault();
            return;
        }
        errors.textContent = '';
        submitting = true;
    });
    submitForm.addEventListener('htmx:afterRequest', event => {
        submitting = false;
        if (event.detail.xhr.status === 409) startFresh.hidden = false;
        if (event.detail.xhr.status >= 400 && errors.textContent) errors.scrollIntoView({ block: 'nearest' });
    });
    if (resumeID) update('read');
})();
