(() => {
    const tree = document.getElementById('file-tree');
    const randomPanel = document.getElementById('random-panel');
    const findPanel = document.getElementById('find-panel');
    const randomForm = document.getElementById('random-subset-form');
    const findForm = document.getElementById('find-aods-form');
    const randomPath = document.getElementById('path-random');
    const findPath = document.getElementById('path-find');
    const draft = document.getElementById('dataset-browser-draft');
    const errors = document.getElementById('errors');
    const overlay = document.getElementById('file-list-overlay');
    const rowTemplate = document.getElementById('dataset-file-row');
    const submitForm = document.getElementById('submit-dataset-form');
    const selectedPane = document.getElementById('selected-pane');
    const available = makePane('available', 'file-list', 'select');
    const selected = makePane('selected', 'selected-files', 'remove');
    let busy = false;
    let submitting = false;

    function setDatasetPath(path) {
        randomPath.value = findPath.value = path.trim();
    }
    window.setDatasetPath = setDatasetPath;
    tree.addEventListener('htmx:afterSwap', event => {
        if (event.detail.target === tree) {
            setDatasetPath(document.getElementById('tree-current-path').textContent);
        }
    });

    function showFindPanel(show) {
        randomPanel.classList.toggle('hidden', show);
        findPanel.classList.toggle('hidden', !show);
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
        findPanel.setAttribute('aria-busy', 'true');
        selectedPane.setAttribute('aria-busy', 'true');
        if (route !== 'file-browser') overlay.classList.add('htmx-request');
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
            if (route !== 'file-browser') setDatasetPath(result.path);
            if (route === 'select-random-aods') {
                showFindPanel(true);
                findPath.focus({ preventScroll: true });
            }
        } catch (error) {
            errors.textContent = error.message || 'Could not load files. Try again.';
        } finally {
            busy = false;
            overlay.classList.remove('htmx-request');
            findPanel.setAttribute('aria-busy', 'false');
            selectedPane.setAttribute('aria-busy', 'false');
        }
    }

    document.getElementById('switch-to-find-button').addEventListener('click', () => {
        if (busy || submitting) return;
        findPath.value = randomPath.value;
        showFindPanel(true);
        findPath.focus({ preventScroll: true });
        if (findPath.value.trim()) findForm.requestSubmit();
    });
    document.getElementById('switch-to-random-button').addEventListener('click', () => {
        if (busy || submitting) return;
        randomPath.value = findPath.value;
        showFindPanel(false);
        randomPath.focus({ preventScroll: true });
    });
    findForm.addEventListener('submit', event => {
        event.preventDefault();
        update('find-aods', Object.fromEntries(new FormData(findForm)));
    });
    randomForm.addEventListener('submit', event => {
        event.preventDefault();
        if (busy || submitting) return;
        if (selected.count && !confirm('You already have files in Selected files. The random subset will replace them. Do you want to continue?')) return;
        update('select-random-aods', Object.fromEntries(new FormData(randomForm)));
    });
    submitForm.addEventListener('htmx:beforeRequest', event => {
        if (busy || submitting) {
            event.preventDefault();
            return;
        }
        errors.textContent = '';
        submitting = true;
    });
    submitForm.addEventListener('htmx:afterRequest', () => { submitting = false; });
})();
