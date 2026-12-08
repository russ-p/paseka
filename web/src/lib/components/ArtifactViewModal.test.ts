import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import ArtifactViewModal from './ArtifactViewModal.svelte';
import ArtifactViewModalHarness from './ArtifactViewModalHarness.svelte';
import { artifactView } from '../../tests/fixtures';
import type { ArtifactContent } from '$lib/api/types';

const pele = vi.hoisted(() => ({ mountAsync: vi.fn() }));
const files = vi.hoisted(() => ({ downloadBlob: vi.fn() }));

vi.mock('pele/lazy', () => pele);
vi.mock('$lib/download', () => files);

function stubContent(content: ArtifactContent | Response): ReturnType<typeof vi.fn> {
	const mock = vi.fn(async () =>
		content instanceof Response ? content : new Response(JSON.stringify(content))
	);
	vi.stubGlobal('fetch', mock);
	return mock;
}

/** The preview and the download are two requests; route them by path. */
function stubArtifactFetch(options: {
	preview?: ArtifactContent | Response;
	download?: Response | Promise<Response>;
}): ReturnType<typeof vi.fn> {
	const mock = vi.fn(async (url: RequestInfo | URL) => {
		if (String(url).includes('/artifacts/download')) {
			return options.download ?? new Response('missing', { status: 500 });
		}
		const preview = options.preview ?? { ref: 'notes.md', content: 'body' };
		return preview instanceof Response ? preview : new Response(JSON.stringify(preview));
	});
	vi.stubGlobal('fetch', mock);
	return mock;
}

afterEach(() => {
	vi.unstubAllGlobals();
	pele.mountAsync.mockReset();
	files.downloadBlob.mockReset();
});

describe('ArtifactViewModal', () => {
	it('names the artifact and its comb path in the dialog', () => {
		stubContent({ ref: 'notes.md', content: 'body' });
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose: vi.fn()
		});

		const dialog = screen.getByRole('dialog', { name: 'Adapter seam notes' });
		expect(dialog).toBeInTheDocument();
		expect(
			screen.getByText('note · .paseka/runs/trace-01a0bd6963faa14f/artifacts/notes.md')
		).toBeInTheDocument();
	});

	it('requests the content for the selected ref', async () => {
		const mock = stubContent({ ref: 'notes.md', content: 'body' });
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose: vi.fn()
		});

		await waitFor(() =>
			expect(mock).toHaveBeenCalledWith(
				'/api/traces/trace-1/artifacts?ref=.paseka%2Fruns%2Ftrace-01a0bd6963faa14f%2Fartifacts%2Fnotes.md',
				undefined
			)
		);
	});

	it('renders server-rendered markdown as HTML', async () => {
		stubContent({
			ref: 'notes.md',
			content: '# Seam',
			contentHtml: '<h1 id="seam">Seam</h1><p>Body text</p>'
		});
		const { container } = render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose: vi.fn()
		});

		await waitFor(() => expect(container.querySelector('.artifact-body h1')).toBeInTheDocument());
		expect(container.querySelector('.artifact-body h1')).toHaveTextContent('Seam');
		expect(container.querySelector('.artifact-body')).toHaveTextContent('Body text');
	});

	it('hydrates a Mermaid fence instead of leaving its source on screen', async () => {
		const destroy = vi.fn();
		pele.mountAsync.mockImplementation(async (host: HTMLElement) => {
			host.innerHTML = '<svg data-testid="mermaid-diagram"></svg>';
			return { error: undefined, source: '', destroy };
		});
		stubContent({
			ref: 'notes.md',
			content: '```mermaid\ngraph TD\n  A --> B\n```',
			contentHtml: '<pre><code class="language-mermaid">graph TD\n  A --&gt; B</code></pre>'
		});
		const { container, unmount } = render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose: vi.fn()
		});

		await waitFor(() =>
			expect(container.querySelector('[data-testid="mermaid-diagram"]')).toBeInTheDocument()
		);
		expect(pele.mountAsync).toHaveBeenCalledWith(
			container.querySelector('.artifact-diagram-host'),
			'graph TD\n  A --> B',
			{
				links: false,
				images: false,
				limit: 20_000,
				outputLimit: 1_000_000,
				maxEdges: 500,
				zoom: 'auto',
				fontSize: 14,
				responsive: true,
				autoDirection: true
			}
		);

		unmount();
		await waitFor(() => expect(destroy).toHaveBeenCalledTimes(1));
	});

	it('falls back to a preformatted block for plain text', async () => {
		stubContent({ ref: 'patch.diff', content: 'diff --git a/x b/x' });
		const { container } = render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView({ ref: 'patch.diff', title: 'Patch' }),
			onclose: vi.fn()
		});

		await waitFor(() => expect(container.querySelector('pre')).toBeInTheDocument());
		expect(container.querySelector('pre')).toHaveTextContent('diff --git a/x b/x');
		expect(container.querySelector('.artifact-body')).toBeNull();
	});

	it('discards a body for an artifact the operator already moved off', async () => {
		const user = userEvent.setup();
		/** The first read is slow, so its answer lands after the operator moved on. */
		const slowRead = new Promise<void>((resolve) => setTimeout(resolve, 40));
		vi.stubGlobal(
			'fetch',
			vi.fn(async (url: RequestInfo | URL) => {
				const ref = new URL(String(url), 'http://x').searchParams.get('ref') ?? '';
				if (ref === 'notes.md') await slowRead;
				return new Response(JSON.stringify({ ref, content: `body of ${ref}` }));
			})
		);

		render(ArtifactViewModalHarness, {
			first: artifactView({ ref: 'notes.md' }),
			second: artifactView({ ref: 'other.md' })
		});
		await user.click(screen.getByRole('button', { name: 'Open second' }));

		await waitFor(() => expect(document.body.textContent).toContain('body of other.md'));
		expect(document.body.textContent).not.toContain('body of notes.md');
	});

	it('shows the server reason instead of an empty body when it omits one', async () => {
		stubContent({ ref: 'report.bin', omitted: 'binary or invalid UTF-8' });
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView({ ref: 'report.bin', title: 'Report' }),
			onclose: vi.fn()
		});

		expect(await screen.findByText('binary or invalid UTF-8')).toBeInTheDocument();
		expect(screen.queryByText('Empty file.')).not.toBeInTheDocument();
	});

	it('sizes the file it would not show, because the reason alone decides nothing', async () => {
		stubContent({ ref: 'big.json', omitted: 'file too large for inline preview', bytes: 600 * 1024 });
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView({ ref: 'big.json', title: 'State' }),
			onclose: vi.fn()
		});

		// "Too large" leaves a 600 KiB file and a 600 GiB one looking identical, so the
		// choice between raising the cap, paging it, and looking elsewhere is a guess.
		expect(await screen.findByText('file too large for inline preview')).toBeInTheDocument();
		expect(screen.getByText(/600 KiB/)).toBeInTheDocument();
	});

	it('leaves the size out when the server could not measure the file', async () => {
		stubContent({ ref: 'report.bin', omitted: 'binary or invalid UTF-8' });
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView({ ref: 'report.bin' }),
			onclose: vi.fn()
		});

		expect(await screen.findByText('binary or invalid UTF-8')).toBeInTheDocument();
		expect(document.body.textContent).not.toContain('0 B');
	});

	it('says so for a genuinely empty file', async () => {		stubContent({ ref: 'empty.md' });
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView({ ref: 'empty.md' }),
			onclose: vi.fn()
		});

		expect(await screen.findByText('Empty file.')).toBeInTheDocument();
	});

	it('reports a failed read as an alert and keeps the dialog open', async () => {
		stubContent(new Response('artifact is gone', { status: 404 }));
		const onclose = vi.fn();
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose
		});

		expect(await screen.findByRole('alert')).toHaveTextContent('artifact is gone');
		expect(screen.getByRole('dialog')).toBeInTheDocument();
		expect(onclose).not.toHaveBeenCalled();
	});

	it('closes on the footer button and on Escape', async () => {
		const user = userEvent.setup();
		stubContent({ ref: 'notes.md', content: 'body' });
		const onclose = vi.fn();
		const { unmount } = render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose
		});

		await user.click(screen.getByRole('button', { name: 'Close' }));
		expect(onclose).toHaveBeenCalledTimes(1);
		unmount();

		render(ArtifactViewModal, { open: true, traceId: 'trace-1', artifact: artifactView(), onclose });
		await user.keyboard('{Escape}');
		expect(onclose).toHaveBeenCalledTimes(2);
	});

	it('saves the raw file under the server attachment name', async () => {
		const user = userEvent.setup();
		const mock = stubArtifactFetch({
			preview: { ref: 'notes.md', content: 'body' },
			download: new Response('raw bytes', {
				status: 200,
				headers: { 'Content-Disposition': 'attachment; filename="notes.md"' }
			})
		});
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose: vi.fn()
		});

		await user.click(await screen.findByRole('button', { name: 'Download' }));

		await waitFor(() => expect(files.downloadBlob).toHaveBeenCalledTimes(1));
		const [blob, filename] = files.downloadBlob.mock.calls[0] as [Blob, string];
		expect(filename).toBe('notes.md');
		expect(await blob.text()).toBe('raw bytes');
		expect(
			mock.mock.calls.some(([url]) => String(url).includes('/artifacts/download?ref='))
		).toBe(true);
	});

	// The omitted body is the case the download exists for: binary and oversized
	// files never reach the preview, so the button cannot depend on it.
	it('downloads a body the preview omitted', async () => {
		const user = userEvent.setup();
		stubArtifactFetch({
			preview: { ref: 'big.log', omitted: 'file too large for inline preview', bytes: 600 * 1024 },
			download: new Response('full log', {
				status: 200,
				headers: { 'Content-Disposition': 'attachment; filename="big.log"' }
			})
		});
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView({ ref: 'big.log', title: 'Big log' }),
			onclose: vi.fn()
		});

		expect(await screen.findByText('file too large for inline preview')).toBeInTheDocument();
		const button = screen.getByRole('button', { name: 'Download' });
		expect(button).toBeEnabled();

		await user.click(button);

		await waitFor(() => expect(files.downloadBlob).toHaveBeenCalledTimes(1));
		expect(files.downloadBlob.mock.calls[0]?.[1]).toBe('big.log');
	});

	// A folded proposal names a directory, so a file download would only ever be
	// an error. The footer explains the row instead of offering the button.
	it('offers no file download for a skill-proposal bundle', async () => {
		stubArtifactFetch({
			preview: {
				ref: '.paseka/runs/trace-1/artifacts/skill-proposals/paseka-release',
				omitted: 'binary or invalid UTF-8'
			}
		});
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView({
				ref: '.paseka/runs/trace-1/artifacts/skill-proposals/paseka-release',
				artifactKind: 'skill-proposal',
				title: 'paseka-release',
				skill: 'paseka-release'
			}),
			onclose: vi.fn()
		});

		expect(await screen.findByText(/skill-proposal bundle \(a directory\)/)).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Download' })).not.toBeInTheDocument();
		expect(files.downloadBlob).not.toHaveBeenCalled();
	});

	it('reports a failed download in the dialog and leaves it open', async () => {
		const user = userEvent.setup();
		stubArtifactFetch({
			preview: { ref: 'notes.md', content: 'body' },
			download: new Response('artifact is gone', { status: 404 })
		});
		const onclose = vi.fn();
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose
		});

		await user.click(await screen.findByRole('button', { name: 'Download' }));

		expect(await screen.findByRole('alert')).toHaveTextContent('artifact is gone');
		expect(screen.getByRole('dialog')).toBeInTheDocument();
		expect(onclose).not.toHaveBeenCalled();
		expect(files.downloadBlob).not.toHaveBeenCalled();
	});

	it('goes busy while downloading and does not fire a duplicate request', async () => {
		const user = userEvent.setup();
		let release!: (response: Response) => void;
		const pending = new Promise<Response>((resolve) => {
			release = resolve;
		});
		const mock = stubArtifactFetch({
			preview: { ref: 'notes.md', content: 'body' },
			download: pending
		});
		render(ArtifactViewModal, {
			open: true,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose: vi.fn()
		});

		await user.click(await screen.findByRole('button', { name: 'Download' }));
		const busy = await screen.findByRole('button', { name: 'Downloading…' });
		expect(busy).toBeDisabled();

		await user.click(busy);
		const downloads = mock.mock.calls.filter(([url]) =>
			String(url).includes('/artifacts/download')
		);
		expect(downloads).toHaveLength(1);

		release(
			new Response('raw bytes', {
				status: 200,
				headers: { 'Content-Disposition': 'attachment; filename="notes.md"' }
			})
		);
		await waitFor(() => expect(files.downloadBlob).toHaveBeenCalledTimes(1));
	});

	it('fetches nothing while it is closed', () => {
		const mock = stubContent({ ref: 'notes.md', content: 'body' });
		render(ArtifactViewModal, {
			open: false,
			traceId: 'trace-1',
			artifact: artifactView(),
			onclose: vi.fn()
		});

		expect(mock).not.toHaveBeenCalled();
		expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
	});
});
