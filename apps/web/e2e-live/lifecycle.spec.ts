// Live end-to-end: the MVP promise, unmocked (workstream 10D).
//
//   sign up → upload → wait for ingestion → ask with a citation → open the
//   cited source → export the workspace's knowledge → delete the account
//
// Nothing here is stubbed. The browser talks to the real Next.js app; the app's
// BFF talks to the real Go API on the stack in docker-compose.e2e.yml, which
// writes to a real Postgres, Redis, Neo4j and MinIO. There is no route
// interception in this directory — every request leaves the process.
//
// The steps are serial because they are one flow over shared state (an
// account, an uploaded item, an export). If a step fails the ones after it
// cannot be meaningful, so `describe.serial` stops them rather than reporting
// a cascade of confusion.

import { expect, request, test, type APIRequestContext } from '@playwright/test';

import {
  API_URL,
  REQUIRE_MODEL,
  WEB_URL,
  createExport,
  deleteAccount,
  downloadExport,
  hasModelCredential,
  inviteUser,
  login,
  loginStillWorks,
  query,
  transferOwnership,
  uniqueEmail,
  uploadTextDocument,
  waitForExport,
  waitForIngestion,
  ask,
  type Session,
} from './support/api';

/** The one odd word retrieval can match on without a real embedding model. */
const RARE = 'zorblat-9f3c';
const PASSWORD = 'e2e-live-Correct-Horse-1';

const DOC_TITLE = `E2E ${RARE} launch note`;
const DOC_BODY = `# ${DOC_TITLE}

The ${RARE} launch is owned by the Platform team. The release train for
${RARE} departs on the fourth Tuesday and the rollback owner is Dana Okafor.
This passage exists so a real retrieval arm can find it and cite it.`;

test.describe.serial('live: full knowledge lifecycle against a real API + DB', () => {
  let api: APIRequestContext;
  let session: Session;
  let documentId = '';
  let exportId = '';
  let exportBytes: Buffer = Buffer.alloc(0);

  const email = uniqueEmail('lifecycle');
  const workspaceName = `E2E Workspace ${RARE}`;

  test.beforeAll(async () => {
    // A real HTTP client against the live API — used for the steps the UI does
    // not expose as a single click (poll a job, mint a token, transfer
    // ownership). It is the same server the browser is hitting.
    api = await request.newContext({ baseURL: API_URL });
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test('signs up through the real form and uploads a document that becomes searchable', async ({ page }) => {
    await page.goto('/register');

    await page.fill('#name', 'E2E Lifecycle');
    await page.fill('#workspaceName', workspaceName);
    await page.fill('#email', email);
    await page.fill('#password', PASSWORD);
    await page.fill('#confirmPassword', PASSWORD);
    await page.click('#do-register');

    // The app logged the new account straight in and navigated away from the
    // form — proof the browser sign-up really produced a session, not just an
    // API token handed back to a script.
    await page.waitForURL((u) => !u.pathname.startsWith('/register'), { timeout: 60_000 });

    // ...and the browser is holding the profile the client only writes once
    // the BFF has returned a registration session.
    const profile = await page.evaluate(() => {
      try {
        return JSON.parse(window.localStorage.getItem('cb_user') || 'null');
      } catch {
        return null;
      }
    });
    expect(profile?.email, 'the browser holds the signed-up profile').toBe(email);

    // Take a session for the rest of the flow the way any client would — by
    // signing in with the credentials the form just created. (Reading the
    // register response body in the browser is a race: the app replaces the
    // document the moment it is logged in, and Chromium discards the body.)
    session = await login(api, email, PASSWORD, 'E2E Lifecycle');

    // Upload a real document and wait for the real pipeline to make it
    // searchable. Without an AI key the item still reaches `completed` —
    // enrichment is skipped with a warning, it never fails the job.
    const uploaded = await uploadTextDocument(api, session.accessToken, `${RARE}.md`, DOC_BODY);
    documentId = uploaded.id;
    expect(documentId, 'uploaded document id').toBeTruthy();

    const status = await waitForIngestion(api, session.accessToken, documentId);
    expect(status.status, 'document reached the searchable state').toBe('completed');
  });

  test('retrieval finds the uploaded document and returns it as a citable source', async () => {
    expect(session, 'a session was created in the signup step').toBeTruthy();

    const hits = await query(api, session.accessToken, RARE);
    const cited = hits.find((h) => h.document_id === documentId);

    expect(
      cited,
      `retrieval over /search/query found no passage from the uploaded document (${hits.length} hits)`,
    ).toBeTruthy();
    // A passage is only citable if it points at the item it came from.
    expect(cited!.url, 'the source link points at the uploaded item').toContain(`/knowledge/${documentId}`);
    expect(cited!.title, 'the source carries the item title').toContain(RARE);
  });

  test('generates a grounded answer that cites the uploaded document', async () => {
    // An answer needs a real model. Without a provider credential the API has
    // nothing to generate with, so this step is reported SKIPPED rather than
    // asserted against a fake. A run that must prove the answer path sets
    // E2E_REQUIRE_MODEL=1, which turns that skip into a failure instead — a
    // skipped step is not evidence that the path works.
    const missingCredential = !hasModelCredential();
    if (missingCredential && !REQUIRE_MODEL) {
      // Say it in the run output too: the list reporter does not print a skip
      // annotation, and a green suite that quietly skipped the answer path is
      // exactly the overclaim this suite exists to prevent.
      console.log(
        '\nSKIPPED: the answer/citation step needs a real model and no provider credential is set. ' +
          'Set QWEN_API_KEY (or GEMINI_/GLM_/OPENAI_/ANTHROPIC_API_KEY) and re-run to exercise it; ' +
          'E2E_REQUIRE_MODEL=1 turns this skip into a failure.\n',
      );
    }
    test.skip(
      missingCredential && !REQUIRE_MODEL,
      'no AI provider credential in the environment (set QWEN_API_KEY / GEMINI_API_KEY / ' +
        'GLM_API_KEY / OPENAI_API_KEY / ANTHROPIC_API_KEY; the compose file passes them through)',
    );
    expect(
      missingCredential,
      'E2E_REQUIRE_MODEL=1 requires a provider credential (QWEN/GEMINI/GLM/OPENAI/ANTHROPIC_API_KEY), ' +
        'and none is set — the answer path cannot be proven, so this run fails rather than skips',
    ).toBe(false);

    const answer = await ask(api, session.accessToken, `Who owns the ${RARE} launch?`);
    expect(answer.answer.trim().length, 'the answer is not empty').toBeGreaterThan(0);

    const citedIds = answer.evidence.map((e) => e.document_id);
    expect(citedIds, 'the answer cites the uploaded document').toContain(documentId);
  });

  test('opens the cited source in the browser', async ({ page }) => {
    expect(documentId, 'a document was uploaded in the first step').toBeTruthy();

    // Give the browser the same session the real form produced: the httpOnly
    // `token` cookie the BFF set, the `refresh_token` cookie that lives beside
    // it (the shell calls POST /api/auth/refresh the moment it hydrates, and a
    // missing refresh cookie makes the app clear the session and bounce to
    // /login), and the `cb_user` profile the client reads.
    await page.context().addCookies([
      { name: 'token', value: session.accessToken, url: WEB_URL, httpOnly: true, sameSite: 'Lax' },
      {
        name: 'refresh_token',
        value: session.refreshToken,
        domain: 'localhost',
        path: '/api/auth',
        httpOnly: true,
        sameSite: 'Lax',
      },
    ]);
    await page.addInitScript(
      (user) => {
        try {
          window.localStorage.setItem('cb_user', JSON.stringify(user));
        } catch {
          /* private mode — the page falls back to an unauthenticated render */
        }
      },
      { id: session.userId, email: session.email, name: session.name, role: 'owner', plan: 'solo' },
    );

    await page.goto(`${WEB_URL}/knowledge/${documentId}`);

    // The cited source opens as the real item, not a login redirect.
    await expect(page).not.toHaveURL(/\/login/);
    await expect(page.getByText(RARE).first()).toBeVisible({ timeout: 30_000 });

    // Opening the app hydrates the shell, and the shell silently refreshes the
    // session on load — POST /auth/refresh ROTATES it: the backend revokes the
    // old session row and issues a new one (AuthService.Refresh). That is
    // correct product behaviour, and it means the access token this spec has
    // been holding is now revoked. So re-authenticate, exactly as the user's
    // other device would have to after this one refreshed.
    session = await login(api, email, PASSWORD, 'E2E Lifecycle');
  });

  test('exports the workspace knowledge as a real ZIP archive', async () => {
    const job = await createExport(api, session.accessToken, 'workspace');
    exportId = job.id;

    const finished = await waitForExport(api, session.accessToken, exportId);
    expect(finished.status, 'export job finished').toBe('completed');
    expect(finished.item_count, 'the export contains at least the uploaded item').toBeGreaterThan(0);
    expect(finished.bytes, 'the archive is not empty').toBeGreaterThan(0);

    const download = await downloadExport(api, session.accessToken, exportId);
    exportBytes = download.bytes;

    expect(download.contentType, 'download content type').toContain('application/zip');
    expect(download.disposition, 'download is named as a .zip attachment').toMatch(/\.zip"?\s*$/);
    expect(download.sha256, 'the response carries the archive digest').toMatch(/^[0-9a-f]{64}$/);

    // A real ZIP central-directory magic, not a JSON error dressed as a file.
    expect(exportBytes.subarray(0, 4).toString('latin1'), 'PK\\x03\\x04 zip magic').toBe('PK\u0003\u0004');
    expect(exportBytes.length, 'downloaded length matches the job').toBe(finished.bytes);

    const asText = exportBytes.toString('latin1');
    expect(asText, 'the archive holds the export manifest').toContain('bundle.json');
    expect(asText, 'the archive holds the uploaded document, named by its id').toContain(documentId.slice(0, 8));
  });

  test('deletes the account, which erases the login', async () => {
    expect(session, 'a session exists to delete').toBeTruthy();

    // A brand-new registrant is the sole owner of their workspace, and account
    // deletion refuses to leave a workspace ownerless. Hand ownership to a
    // second member first — exactly what the product asks a real user to do.
    const successor = await inviteUser(
      api,
      session.accessToken,
      uniqueEmail('successor'),
      'E2E Successor',
      'admin',
    );
    await transferOwnership(api, session.accessToken, successor.id);

    await deleteAccount(api, session.accessToken, session.email);

    // The account is genuinely gone: the same credentials no longer sign in.
    const login = await loginStillWorks(api, session.email, PASSWORD);
    expect(login.works, `login after deletion → HTTP ${login.status} ${login.code ?? ''}`).toBe(false);

    // And the exported archive was a real file this account produced.
    expect(exportBytes.length, 'the export step produced a real archive').toBeGreaterThan(0);
  });
});
