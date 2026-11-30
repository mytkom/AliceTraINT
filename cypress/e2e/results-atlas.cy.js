describe('Results atlas', () => {
    beforeEach(() => {
        cy.visit('/login');
        cy.visit('/training-tasks?name=Fixture+gallery');
    });

    for (const total of [180, 738]) {
        it(`bounds thumbnails, originals and markup for ${total} plots`, () => {
            cy.intercept('GET', '/plot-thumbnails/**').as('thumb');
            cy.intercept('GET', '/data/*.png').as('original');
            cy.contains('a', `Fixture gallery ${total}`).click();
            cy.contains('#plots [role=status]', `1–6 of ${total}`);
            cy.get('.plot-card').should('have.length', 6);
            cy.get('@original.all').should('have.length', 0);
            cy.get('.plot-card img').first().should(([img]) => {
                expect(img.naturalWidth).to.equal(256);
            });
            cy.get('@thumb.all').its('length').should('be.within', 1, 6);
            cy.document().then(doc => expect(doc.querySelectorAll('*').length).to.be.lessThan(450));
            cy.location('href').then(url => cy.request(url).its('body.length').should('be.lessThan', 45000));
            cy.get('.plot-card').first().invoke('attr', 'href').as('firstPlot', { type: 'static' });
            cy.get('.plot-card').first().click();
            cy.wait('@original');
            cy.contains('.plot-viewer button', 'Next plot').click();
            cy.wait('@original');
            cy.get('.plot-viewer img[src]').should('have.length', 1);
            cy.get('.plot-viewer').trigger('keydown', { key: 'ArrowLeft' });
            cy.get('@firstPlot').then(path => cy.get('.plot-viewer img').should('have.attr', 'src').and('include', path));
            cy.contains('.plot-viewer button', 'Close').click();
            cy.get('.plot-card').first().should('be.focused');
            cy.get('.plot-viewer img').should('not.have.attr', 'src');
            cy.contains('[aria-label="Plot pages"] a', 'Next').click();
            cy.contains('#plots [role=status]', `7–12 of ${total}`);
            cy.get('.plot-card').should('have.length', 6);
            cy.get('@firstPlot').then(path => cy.get('.plot-card').first().should('not.have.attr', 'href', path));
        });
    }

    it('filters legacy names across pages and keeps result actions available', () => {
        cy.contains('a', 'Fixture gallery 180').click();
        cy.get('select[name=category]').select('Training splits');
        cy.get('[name=q]').type('ANTIPROTON');
        cy.contains('button', 'Apply').click();
        cy.contains('#plots [role=status]', '1–5 of 5 plots');
        cy.get('.plot-card').should('have.length', 5).each(card => {
            expect(card.text()).to.include('antiproton_Split.TRAIN');
        });
        cy.get('[name=q]').clear().type('%');
        cy.contains('button', 'Apply').click();
        cy.contains('No plots match these filters.');
        cy.contains('Clear filters').click();
        cy.location('pathname').then(path => {
            for (const [category, count] of [
                ['Efficiency', 30], ['Purity', 34], ['Precision-recall', 30],
                ['Training splits', 30], ['Detector availability', 30], ['Correlations', 5], ['Particle composition', 5], ['Missing detectors', 5],
                ['Detector importance', 5], ['Other', 5], ['Validation curves', 1],
            ]) {
                cy.request({ url: path, qs: { category } }).then(({ body }) => {
                    expect(body).to.include(`of ${count} plots`);
                });
            }
        });
        cy.get('select[name=category]').select('Validation curves');
        cy.contains('button', 'Apply').click();
        cy.get('.plot-card').should('have.length', 1).and('contain.text', 'p_purity_optimized_threshold.png');
        cy.contains('.task-detail-metadata a', 'Mixed periods 2023').should('have.attr', 'href', '/training-datasets/1');
        cy.get('.atlas-logs a[target=_blank]').should('have.attr', 'href', '/data/pdi_plots_out.log');
        cy.get('.atlas-models a[download]').should('have.attr', 'href', '/data/pion.onnx');
        cy.get('.atlas-sidebar a[download]').each(link => cy.request(link.attr('href')).its('status').should('eq', 200));
        cy.get('#copy-task-config').should('be.enabled');
        cy.contains('a', 'Reuse in new task').should('have.attr', 'href').and('include', 'fromTask=');
        cy.intercept('POST', '**/upload-to-ccdb', { statusCode: 200 }).as('upload');
        cy.window().then(win => {
            const confirm = cy.stub(win, 'confirm').as('confirm');
            confirm.onFirstCall().returns(false);
            confirm.onSecondCall().returns(true);
        });
        cy.contains('button', 'Upload to CCDB').click();
        cy.get('@upload.all').should('have.length', 0);
        cy.get('@confirm').should('have.been.calledOnceWithExactly', 'Are you sure you want to upload Fixture gallery 180?');
        cy.contains('button', 'Upload to CCDB').click();
        cy.wait('@upload');
    });

    it('requires sign-in to revalidate a cached preview', () => {
        cy.contains('a', 'Fixture gallery 180').click();
        cy.get('.plot-card img').first().invoke('attr', 'src').then(url => {
            cy.request(url).then(response => {
                expect(response.headers['cache-control']).to.equal('private, no-cache');
                const headers = { 'If-None-Match': response.headers.etag };
                cy.request({ url, headers }).its('status').should('eq', 304);
                cy.clearCookies();
                cy.request({ url, headers, failOnStatusCode: false }).its('status').should('eq', 401);
            });
        });
    });
});
