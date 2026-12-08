/// <reference types="cypress" />

describe('Training Dataset Management', () => {
    beforeEach(() => {
        cy.visit('/login');
    });

    const generateUniqueName = (prefix) => {
        const uuid = Cypress._.random(0, 1e6);
        return `${prefix}_${uuid}`;
    };

    const selectFiles = () => {
        cy.contains('#file-tree button', 'Small fixture run').click();
        cy.get('#tree-current-path').should('have.text', '/alice/sim/2024/LHC24f3/0/523397');
        cy.get('#switch-to-find-button').click();

        const rows = '#file-list li button';
        cy.get(rows).should('have.length', 8);
        for (let i = 0; i < 5; i++) {
            cy.get(rows).first().click();
        }
        cy.get('#selected-files li').should('have.length', 5);
    };

    it('creates and removes a dataset', () => {
        cy.get('main a')
            .contains('Create Training Dataset')
            .click();

        const testName = generateUniqueName('LHC24f3');
        cy.get('#train-dataset-name').type(testName);

        selectFiles();

        cy.get('#submit-dataset-form button[type="submit"]')
            .contains('Submit')
            .click();

        const datasetEntry = cy.contains('#training-datasets-listing a', testName).closest('[data-dataset-row]')
        datasetEntry.should('exist')
        datasetEntry.within(() => cy.get('button').contains('Remove').click())

        cy.get('[data-dataset-row]').should('have.length', 25).and('not.contain.text', testName)
    });

    it('keeps both file lists bounded and saves the entire selection', () => {
        const available = '#file-list li';
        const selected = '#selected-files li';
        const selectedSummary = '#selected-summary';
        const assertBoundedResponse = alias => cy.wait(alias).then(({ response }) => {
            expect(response.statusCode).to.be.oneOf([200, 201]);
            expect(JSON.stringify(response.body).length).to.be.lessThan(30000);
            expect(response.body.available.files).to.have.length.at.most(50);
            expect(response.body.selected.files).to.have.length.at.most(50);
        });

        cy.intercept('POST', '/training-datasets/drafts').as('createDraft');
        cy.intercept('PUT', '/training-datasets/drafts/*/search').as('findAods');
        cy.intercept('PUT', '/training-datasets/drafts/*/selection').as('randomAods');
        cy.intercept('GET', /\/training-datasets\/drafts\/[^/?]+\?/).as('pageDraft');
        cy.intercept('PATCH', '/training-datasets/drafts/*/selection?*').as('editSelection');
        cy.intercept('POST', '/training-datasets').as('createDataset');
        cy.contains('main a', 'Create Training Dataset').click();

        cy.contains('#file-tree button', '10,581 AODs').click();
        cy.get('#path-find').should('have.value', '/alice/sim/2024/LHC24f3/0');
        cy.get('#switch-to-find-button').click();
        assertBoundedResponse('@createDraft');
        cy.get('#available-summary').should('contain.text', '10,581 files · 28.87 TB');
        cy.get(available).should('have.length', 50).first().should('contain.text', 'LHC24f3-523397-0');
        cy.contains('#available-pane button', 'Next').click();
        assertBoundedResponse('@pageDraft');
        cy.get(available).should('have.length', 50).first().should('contain.text', 'LHC24f3-523397-50');
        cy.get(available).first().find('button').click();
        assertBoundedResponse('@editSelection');
        cy.get(available).first().should('contain.text', 'LHC24f3-523397-51');
        cy.get(selected).should('have.length', 1).and('contain.text', 'LHC24f3-523397-50');

        cy.get('#path-find').clear().type('/alice/sim/2025/LHC25h3c/0');
        cy.get('#switch-to-find-button').click();
        assertBoundedResponse('@findAods');
        cy.get('#available-summary').should('contain.text', '13,355 files · 36.44 TB');
        cy.get(available).should('have.length', 50).first().find('button').click();
        assertBoundedResponse('@editSelection');
        cy.get(selected).should('have.length', 2).and('contain.text', 'LHC24f3-523397-50').and('contain.text', 'LHC25h3c-600000-0');
        cy.get(selectedSummary).should('have.text', '2 files · 5.59 GB');
        cy.get(selected).first().find('button').click();
        assertBoundedResponse('@editSelection');
        cy.get(available).should('not.contain.text', 'LHC24f3').and('have.length', 50);
        cy.get(selectedSummary).should('have.text', '1 file · 2.79 GB');

        cy.get('#switch-to-random-button').click();
        cy.get('#runCount').clear().type('6');
        cy.get('#filesPerRun').clear().type('1001');
        cy.get('#minFileSizeMB').clear().type('0');
        cy.once('window:confirm', () => false);
        cy.get('#random-subset-form button[type="submit"]').click();
        cy.get('#random-subset-form').should('be.visible');
        cy.get(selectedSummary).should('have.text', '1 file · 2.79 GB');

        cy.get('#random-subset-form button[type="submit"]').click();
        cy.wait('@randomAods').its('response.statusCode').should('eq', 422);
        cy.get('#errors').should('contain.text', 'filesPerRun is too high');
        cy.get(selectedSummary).should('have.text', '1 file · 2.79 GB');
        cy.get('#filesPerRun').clear().type('1000');
        cy.get('#random-subset-form button[type="submit"]').click();
        assertBoundedResponse('@randomAods');
        cy.get('#available-summary').should('contain.text', '7,355 files · 20.07 TB');
        cy.get(selectedSummary).should('have.text', '6,000 files · 16.37 TB');
        cy.get(available).should('have.length', 50).first().should('contain.text', 'LHC25h3c-600006-0');
        cy.get(selected).should('have.length', 50).first().should('contain.text', 'LHC25h3c-600000-0');
        cy.document().its('documentElement').should(element => {
            expect(element.querySelectorAll('*').length).to.be.lessThan(650);
        });

        cy.contains('#selected-pane button', 'Next').click();
        assertBoundedResponse('@pageDraft');
        cy.get('#selected-pane .dataset-file-pager span').should('have.text', '2 / 120');
        cy.get(selected).should('have.length', 50);
        cy.get('#selected-files button[aria-label="Remove LHC25h3c-600000-50"]').click();
        assertBoundedResponse('@editSelection');
        cy.get(selectedSummary).should('contain.text', '5,999 files');
        cy.get('#file-list button[aria-label="Select LHC25h3c-600000-50"]').click();
        assertBoundedResponse('@editSelection');
        cy.get(selectedSummary).should('contain.text', '6,000 files');

        const testName = generateUniqueName('Browser subset');
        cy.get('#train-dataset-name').type(testName);
        cy.contains('#submit-dataset-form button[type="submit"]', 'Submit').click();
        cy.wait('@createDataset').then(({ request, response }) => {
            expect(request.body.Draft).to.be.a('string').and.not.be.empty;
            expect(request.body).not.to.have.property('AODFiles');
            expect(response.statusCode).to.equal(201);
        });
        cy.contains('[data-dataset-row] a', testName).click();
        cy.get('#dataset-content').should('contain.text', '6000 files').and('contain.text', '16.37 TB');
        cy.get('[data-aod-run]').should('have.length', 6).each(run => {
            expect(run.text()).to.contain('1000 files');
        });
    });

    it('switches file panes and collapses the directory list on mobile', () => {
        cy.viewport(390, 700);
        cy.contains('main a', 'Create Training Dataset').click();
        cy.contains('#file-tree button', 'Small fixture run').click();
        cy.get('#dataset-directory-toggle').should('have.attr', 'aria-expanded', 'false');
        cy.get('#file-tree').should('not.be.visible');
        cy.get('#switch-to-find-button').click();
        cy.get('#file-list button').first().click();
        cy.contains('.dataset-browser-tabs button', 'Selected (1)').click();
        cy.get('#available-pane').should('not.be.visible');
        cy.get('#selected-pane').should('be.visible');
        cy.get('#selected-files button').click();
        cy.contains('.dataset-browser-tabs button', 'Selected (0)').should('have.attr', 'aria-pressed', 'true');
        cy.contains('.dataset-browser-tabs button', 'Available').click();
        cy.get('#file-list li').should('have.length', 8);
        cy.get('#dataset-directory-toggle').click();
        cy.get('#file-tree').should('be.visible');
    });

    it('resumes a draft from its URL and from the dataset list', () => {
        cy.contains('main a', 'Create Training Dataset').click();
        cy.contains('#file-tree button', 'Small fixture run').click();
        cy.get('#switch-to-find-button').click();
        cy.get('#file-list button').first().click();
        cy.get('#selected-summary').should('contain.text', '1 file');
        cy.location('search').should('match', /^\?draft=[A-Z2-7]+$/).as('draftQuery');
        cy.reload();
        cy.get('#selected-summary').should('contain.text', '1 file');
        cy.get('#path-find').should('have.value', '/alice/sim/2024/LHC24f3/0/523397');

        cy.visit('/training-datasets');
        cy.contains('.dataset-resume summary', 'Resume draft').click();
        cy.get('@draftQuery').then(query => {
            cy.get(`.dataset-resume-list a[href="/training-datasets/new${query}"]`)
                .invoke('text').should('match', /^\d{2}\/\d{2}\/\d{4} \d{2}:\d{2}:\d{2} UTC$/);
            cy.get(`.dataset-resume-list a[href="/training-datasets/new${query}"]`).click();
        });
        cy.get('#selected-summary').should('contain.text', '1 file');
        cy.visit('/training-datasets/new?draft=missing');
        cy.get('#errors').should('contain.text', 'unavailable or has expired');
        cy.contains('a', 'Start a new dataset').click();
        cy.location('search').should('be.empty');
        cy.get('#selected-summary').should('contain.text', '0 files');
    });

    it('applies list filters in SQL and restores the view through navigation', () => {
        const rows = '[data-dataset-row]';
        cy.intercept('GET', '/training-datasets/list?*').as('datasets');
        cy.get('input[name="name"]').type('Paging dataset fixture');
        cy.get('input[name="from"]').type('20/11/2024');
        cy.get('input[name="to"]').type('21/11/2024');
        cy.get('select[name="sort"]').select('oldest');
        cy.contains('button', 'Apply').click();

        cy.wait('@datasets').its('response.body').should(body => {
            expect(body.length).to.be.lessThan(40000);
        });
        cy.get(rows).should('have.length', 25).first().should('contain.text', '0001');
        cy.get(rows).first().find('button').should('not.exist');
        cy.get(rows).eq(1).find('button').should('have.text', 'Remove');
        cy.contains('a[rel="next"]', 'Next').click();
        cy.location('search').should('contain', 'page=2');
        cy.get(rows).should('have.length', 25).first().should('contain.text', '0026');

        cy.reload();
        cy.get('input[name="from"]').should('have.value', '20/11/2024');
        cy.get('input[name="to"]').should('have.value', '21/11/2024');
        cy.get(rows).first().should('contain.text', '0026');
        cy.go('back');
        cy.get(rows).first().should('contain.text', '0001');
        cy.go('forward');
        cy.get(rows).first().should('contain.text', '0026');

        cy.intercept('GET', '/training-datasets/filter-choices/owner?*').as('owners');
        cy.get('#dataset-owner-value').click();
        cy.get('#dataset-owner-search').type('nbohr');
        cy.wait('@owners').its('response.body').should('have.length', 1);
        cy.contains('#dataset-owner-choices button', 'Niels Bohr').click();
        cy.contains('button', 'Apply').click();
        cy.location('search').should('contain', 'owner=2').and('not.contain', 'page=');
        cy.get(rows).should('have.length', 25).first().should('contain.text', '0001');
        cy.get(rows).find('button').should('not.exist');
        cy.contains('a[rel="next"]', 'Next').click();
        cy.get(rows).first().should('contain.text', '0051');
        cy.reload();
        cy.get('#dataset-owner-value').should('have.text', 'Niels Bohr (nbohr)');
        cy.go('back');
        cy.get(rows).first().should('contain.text', '0001');
        cy.go('forward');
        cy.get(rows).first().should('contain.text', '0051');
    });

    it('pages the run summaries of another user’s dataset and keeps whole-period totals', () => {
        cy.visit('/training-datasets?name=Run+paging+fixture');
        cy.get('[data-dataset-row]').should('have.length', 1).and('contain.text', 'Niels Bohr');
        cy.get('[data-dataset-row]').should('not.contain.text', 'LHC24f3');
        cy.contains('[data-dataset-row] a', 'Run paging fixture').click();

        cy.get('#dataset-content').should('contain.text', 'LHC24f3').and('contain.text', '10581 files');
        cy.get('[data-aod-run]').should('have.length', 50).first().should('contain.text', 'Run 523397');
        cy.contains('a[rel="next"]', 'Next').click();
        cy.location('search').should('eq', '?page=2');
        cy.get('[data-aod-run]').should('have.length', 50).first().should('contain.text', 'Run 523447');
        cy.get('#dataset-content').should('contain.text', '10581 files');
        cy.reload();
        cy.get('[data-aod-run]').first().should('contain.text', 'Run 523447');
        cy.go('back');
        cy.get('[data-aod-run]').first().should('contain.text', 'Run 523397');
        cy.go('forward');
        cy.get('[data-aod-run]').first().should('contain.text', 'Run 523447');
        cy.location('pathname').then(path => {
            cy.request(path + '?page=2').its('body').should(body => {
                expect(body.length).to.be.lessThan(55000);
                expect(body).not.to.contain('AO2D.root');
            });
            cy.visit(path + '?page=99');
        });
        cy.contains('No runs on this page.').should('be.visible');
        cy.contains('a', 'First page').click();
        cy.get('[data-aod-run]').should('have.length', 50);
    });

    it('disallows submission without a name', () => {
        cy.get('main a')
            .contains('Create Training Dataset')
            .click();

        cy.get('#submit-dataset-form button[type="submit"]')
            .contains('Submit')
            .click();

        cy.get('#train-dataset-name').should(($input) => {
            expect($input[0].checkValidity()).to.be.false;
            expect($input[0].validationMessage).to.contain('Please fill out this field.');
        });
    });

    it('validation error for duplicated name', () => {
        cy.get('[data-dataset-row] a').first().invoke('text').then(name => {
            let alreadyExisting = name
            cy.wrap(alreadyExisting.trim()).as('alreadyExisting')
        })
        cy.get('main a')
            .contains('Create Training Dataset')
            .click();

        cy.get('@alreadyExisting').then(alreadyExisting => {
            cy.get('#train-dataset-name').type(alreadyExisting);
        })

        selectFiles();

        cy.get('#submit-dataset-form button[type="submit"]')
            .contains('Submit')
            .click();

        cy.get('#errors').should('contain.text', 'Name must be unique')
    });
});
