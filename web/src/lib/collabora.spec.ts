import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from './api/client';
import {
	extensionOf,
	hostMessage,
	officeExtensions,
	opensInOffice,
	originOf,
	postToken,
	readMessage,
	resetOffice,
	stepOf
} from './collabora';

vi.mock('./api/client', () => ({
	api: { GET: vi.fn() },
	call: (p: Promise<unknown>) => p
}));

const EXTS = ['docx', 'doc', 'odt', 'xlsx', 'xls', 'ods'];

describe('which files open', () => {
	it('goes by the extension, in any case', () => {
		expect(extensionOf('Plan.v2.DOCX')).toBe('docx');
		expect(extensionOf('.docx')).toBe('');
		expect(extensionOf('README')).toBe('');
		expect(opensInOffice('Budget.XLSX', EXTS)).toBe(true);
		expect(opensInOffice('deck.pptx', EXTS)).toBe(false);
		expect(opensInOffice('Plan.docx', [])).toBe(false);
	});
});

describe('officeExtensions', () => {
	const get = vi.mocked(api.GET);
	afterEach(() => {
		get.mockReset();
		resetOffice();
	});

	it('reads the instance once', async () => {
		get.mockResolvedValue({ name: 'Mila', version: '1', office: { extensions: EXTS } } as never);
		expect(await officeExtensions()).toEqual(EXTS);
		expect(await officeExtensions()).toEqual(EXTS);
		expect(get).toHaveBeenCalledTimes(1);
	});

	it('is empty without an editor, and asks again after a failure', async () => {
		get.mockRejectedValueOnce(new Error('offline'));
		get.mockResolvedValue({ name: 'Mila', version: '1' } as never);
		expect(await officeExtensions()).toEqual([]);
		expect(await officeExtensions()).toEqual([]);
		expect(await officeExtensions()).toEqual([]);
		expect(get).toHaveBeenCalledTimes(2);
	});
});

describe('postToken', () => {
	/** A document of plain objects, enough for a form. */
	function fakeDocument() {
		type El = Record<string, unknown> & { children: El[] };
		const body = { children: [] as El[], append: (el: El) => body.children.push(el) };
		const sent: El[] = [];
		const doc = {
			body,
			createElement(tag: string) {
				const el: El = { tag, children: [] };
				el.append = (child: El) => el.children.push(child);
				el.submit = () => sent.push({ ...el, children: [...el.children] });
				el.remove = () => body.children.splice(body.children.indexOf(el), 1);
				return el;
			}
		};
		return { doc: doc as unknown as Document, body, sent };
	}

	it('posts the token in a form, never in the address', () => {
		const { doc, body, sent } = fakeDocument();
		postToken(
			doc,
			{
				action_url: 'http://office.test:9980/browser/x/cool.html?WOPISrc=a',
				access_token: 'secret-token',
				access_token_ttl: 1234,
				can_write: true
			},
			'frame-1'
		);
		expect(sent).toHaveLength(1);
		const form = sent[0];
		expect(form.method).toBe('post');
		expect(form.action).toBe('http://office.test:9980/browser/x/cool.html?WOPISrc=a');
		expect(form.target).toBe('frame-1');
		expect(form.hidden).toBe(true);
		const fields = Object.fromEntries(form.children.map((i) => [i.name, i.value]));
		expect(fields).toEqual({ access_token: 'secret-token', access_token_ttl: '1234' });
		expect(form.children.every((i) => i.type === 'hidden')).toBe(true);
		expect(body.children).toHaveLength(0);
	});
});

describe('messages', () => {
	const frame = {} as Window;
	const origin = 'http://office.test:9980';
	const from = (data: unknown, o = origin, source: unknown = frame) =>
		readMessage({ data, origin: o, source: source as Window }, origin, frame);

	it('reads Collabora messages as JSON strings or objects', () => {
		const ready = JSON.stringify({
			MessageId: 'App_LoadingStatus',
			Values: { Status: 'Frame_Ready' }
		});
		expect(from(ready)).toEqual({ id: 'App_LoadingStatus', values: { Status: 'Frame_Ready' } });
		expect(from({ MessageId: 'UI_Close' })).toEqual({ id: 'UI_Close', values: {} });
	});

	it('hears only the frame, from its origin', () => {
		const close = JSON.stringify({ MessageId: 'UI_Close' });
		expect(from(close, 'http://evil.test')).toBeNull();
		expect(from(close, origin, {})).toBeNull();
		expect(from(close, origin, null)).toBeNull();
		expect(readMessage({ data: close, origin, source: frame }, '', frame)).toBeNull();
		expect(readMessage({ data: close, origin, source: frame }, origin, null)).toBeNull();
		expect(from('not json')).toBeNull();
		expect(from(JSON.stringify({ Values: {} }))).toBeNull();
		expect(from(42)).toBeNull();
	});

	it('turns messages into steps', () => {
		const step = (id: string, values: Record<string, unknown> = {}) => stepOf({ id, values });
		expect(step('App_LoadingStatus', { Status: 'Frame_Ready' })).toBe('ready');
		expect(step('App_LoadingStatus', { Status: 'Document_Loaded' })).toBe('loaded');
		expect(step('App_LoadingStatus', { Status: 'Initialized' })).toBeNull();
		expect(step('UI_Close')).toBe('close');
		expect(step('Doc_ModifiedStatus')).toBeNull();
		expect(stepOf(null)).toBeNull();
	});

	it('writes messages for Collabora', () => {
		const m = JSON.parse(hostMessage('Host_PostmessageReady'));
		expect(m.MessageId).toBe('Host_PostmessageReady');
		expect(m.Values).toEqual({});
		expect(typeof m.SendTime).toBe('number');
	});

	it('takes the origin of an address', () => {
		expect(originOf('http://office.test:9980/browser/cool.html?x=1')).toBe(origin);
		expect(originOf('nonsense')).toBe('');
	});
});
