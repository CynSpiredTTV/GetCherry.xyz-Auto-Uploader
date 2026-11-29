export namespace core {
	
	export class Action {
	    label: string;
	    method: string;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.method = source["method"];
	    }
	}
	export class TaskRow {
	    key: string;
	    scenario: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new TaskRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.scenario = source["scenario"];
	        this.detail = source["detail"];
	    }
	}
	export class Late {
	    text: string;
	    button: string;
	
	    static createFrom(source: any = {}) {
	        return new Late(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.button = source["button"];
	    }
	}
	export class Option {
	    id: string;
	    label: string;
	    date: string;
	
	    static createFrom(source: any = {}) {
	        return new Option(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.date = source["date"];
	    }
	}
	export class Days {
	    choice: string;
	    options: Option[];
	    late?: Late;
	    progress: string;
	    upNext: string;
	    tasks: TaskRow[];
	    armed: string;
	
	    static createFrom(source: any = {}) {
	        return new Days(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.choice = source["choice"];
	        this.options = this.convertValues(source["options"], Option);
	        this.late = this.convertValues(source["late"], Late);
	        this.progress = source["progress"];
	        this.upNext = source["upNext"];
	        this.tasks = this.convertValues(source["tasks"], TaskRow);
	        this.armed = source["armed"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Folder {
	    path: string;
	    found: boolean;
	    manual: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Folder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.found = source["found"];
	        this.manual = source["manual"];
	    }
	}
	
	export class Notice {
	    id: number;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new Notice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.text = source["text"];
	    }
	}
	
	export class Row {
	    id: string;
	    time: string;
	    scenario: string;
	    score: string;
	    note: string;
	    tone: string;
	    actions: Action[];
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.scenario = source["scenario"];
	        this.score = source["score"];
	        this.note = source["note"];
	        this.tone = source["tone"];
	        this.actions = this.convertValues(source["actions"], Action);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    mode: string;
	    hotkey: string;
	    hotkeyError: string;
	    sound: boolean;
	    toasts: boolean;
	    autostart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.hotkey = source["hotkey"];
	        this.hotkeyError = source["hotkeyError"];
	        this.sound = source["sound"];
	        this.toasts = source["toasts"];
	        this.autostart = source["autostart"];
	    }
	}
	export class Status {
	    tone: string;
	    text: string;
	    action?: Action;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tone = source["tone"];
	        this.text = source["text"];
	        this.action = this.convertValues(source["action"], Action);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class User {
	    username: string;
	    displayName: string;
	
	    static createFrom(source: any = {}) {
	        return new User(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.username = source["username"];
	        this.displayName = source["displayName"];
	    }
	}
	export class UI {
	    setup: string;
	    version: string;
	    server: string;
	    devServer: boolean;
	    user: User;
	    bench: string;
	    keyPrefix: string;
	    status: Status;
	    folder: Folder;
	    days: Days;
	    session: Row[];
	    waiting: Row[];
	    sendAll: boolean;
	    settings: Settings;
	    notice: Notice;
	
	    static createFrom(source: any = {}) {
	        return new UI(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.setup = source["setup"];
	        this.version = source["version"];
	        this.server = source["server"];
	        this.devServer = source["devServer"];
	        this.user = this.convertValues(source["user"], User);
	        this.bench = source["bench"];
	        this.keyPrefix = source["keyPrefix"];
	        this.status = this.convertValues(source["status"], Status);
	        this.folder = this.convertValues(source["folder"], Folder);
	        this.days = this.convertValues(source["days"], Days);
	        this.session = this.convertValues(source["session"], Row);
	        this.waiting = this.convertValues(source["waiting"], Row);
	        this.sendAll = source["sendAll"];
	        this.settings = this.convertValues(source["settings"], Settings);
	        this.notice = this.convertValues(source["notice"], Notice);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

