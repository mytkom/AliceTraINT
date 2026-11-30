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
        directoryPath.textContent = findPath.value = path;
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
            if (button) update('file-browser', { action: 'page', [name + 'Page']: pane.number + Number(button.dataset.step) });
        });
        list.addEventListener('click', event => {
            const button = event.target.closest('.dataset-file-row');
            if (button) update('file-browser', { action, file: button.parentElement.dataset.path });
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

    async function update(route, values) {
        if (busy || submitting) return;
        busy = true;
        errors.textContent = '';
        panes.setAttribute('aria-busy', 'true');
        try {
            const response = await fetch(route, {
                method: 'POST',
                headers: { 'HX-Request': 'true' },
                body: new URLSearchParams({
                    draft: draft.value,
                    availablePage: available.number,
                    selectedPage: selected.number,
                    ...values,
                }),
            });
            if (response.redirected) throw new Error('Your session ended. Sign in again to start a new dataset.');
            if (!response.ok) throw new Error(await response.text());
            const result = await response.json();
            draft.value = result.draft;
            available.render(result.available, result.path, route !== 'file-browser');
            selected.render(result.selected, '', route === 'select-random-aods');
            tabs[1].textContent = `Selected (${selected.count.toLocaleString()})`;
            if (route !== 'file-browser') {
                findPath.value = result.path;
                setDirectoryExpanded(false);
                showPane('available');
            }
            if (route === 'select-random-aods') {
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
        update('find-aods', Object.fromEntries(new FormData(findForm)));
    });
    randomForm.addEventListener('submit', event => {
        event.preventDefault();
        if (busy || submitting || !findPath.reportValidity()) return;
        if (selected.count && !confirm('You already have files in Selected files. The random subset will replace them. Do you want to continue?')) return;
        update('select-random-aods', { ...Object.fromEntries(new FormData(randomForm)), path: findPath.value });
    });
    submitForm.addEventListener('htmx:beforeRequest', event => {
        if (busy || submitting) {
            event.preventDefault();
            return;
        }
        errors.textContent = '';
        submitting = true;
    });
    submitForm.addEventListener('htmx:afterRequest', event => {
        submitting = false;
        if (event.detail.xhr.status >= 400 && errors.textContent) errors.scrollIntoView({ block: 'nearest' });
    });
})();
