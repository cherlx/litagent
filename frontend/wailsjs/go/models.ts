export namespace epubcheck {
	
	export class Issue {
	    severity: string;
	    id: string;
	    message: string;
	    path: string;
	    line: number;
	    column: number;
	
	    static createFrom(source: any = {}) {
	        return new Issue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.severity = source["severity"];
	        this.id = source["id"];
	        this.message = source["message"];
	        this.path = source["path"];
	        this.line = source["line"];
	        this.column = source["column"];
	    }
	}
	export class Report {
	    version: string;
	    file: string;
	    fatal: number;
	    error: number;
	    warning: number;
	    usage: number;
	    issues: Issue[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.file = source["file"];
	        this.fatal = source["fatal"];
	        this.error = source["error"];
	        this.warning = source["warning"];
	        this.usage = source["usage"];
	        this.issues = this.convertValues(source["issues"], Issue);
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

export namespace main {
	
	export class CoverInfoView {
	    hasOriginal: boolean;
	    originalDataUri: string;
	    templateCount: number;
	    wallpaperDir: string;
	    applied: boolean;
	    plateEnabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CoverInfoView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasOriginal = source["hasOriginal"];
	        this.originalDataUri = source["originalDataUri"];
	        this.templateCount = source["templateCount"];
	        this.wallpaperDir = source["wallpaperDir"];
	        this.applied = source["applied"];
	        this.plateEnabled = source["plateEnabled"];
	    }
	}
	export class FindingView {
	    ruleId: string;
	    section: string;
	    context: string;
	    before: string;
	    after: string;
	
	    static createFrom(source: any = {}) {
	        return new FindingView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.section = source["section"];
	        this.context = source["context"];
	        this.before = source["before"];
	        this.after = source["after"];
	    }
	}
	export class RuleStat {
	    id: string;
	    name: string;
	    category: string;
	    level: string;
	    count: number;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RuleStat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.level = source["level"];
	        this.count = source["count"];
	        this.enabled = source["enabled"];
	    }
	}
	export class MetaInfo {
	    title: string;
	    author: string;
	    lang: string;
	    sections: number;
	    hasCover: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MetaInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.author = source["author"];
	        this.lang = source["lang"];
	        this.sections = source["sections"];
	        this.hasCover = source["hasCover"];
	    }
	}
	export class LoadResult {
	    path: string;
	    name: string;
	    meta: MetaInfo;
	    rules: RuleStat[];
	    findings: FindingView[];
	    total: number;
	    truncated: boolean;
	    guardRejected: number;
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new LoadResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.meta = this.convertValues(source["meta"], MetaInfo);
	        this.rules = this.convertValues(source["rules"], RuleStat);
	        this.findings = this.convertValues(source["findings"], FindingView);
	        this.total = source["total"];
	        this.truncated = source["truncated"];
	        this.guardRejected = source["guardRejected"];
	        this.warnings = source["warnings"];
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
	export class MetaEdit {
	    title: string;
	    authors: string;
	    translators: string;
	    lang: string;
	    seriesName: string;
	    seriesNumber: string;
	    publisher: string;
	    date: string;
	    isbn: string;
	    annotation: string;
	    keywords: string;
	
	    static createFrom(source: any = {}) {
	        return new MetaEdit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.authors = source["authors"];
	        this.translators = source["translators"];
	        this.lang = source["lang"];
	        this.seriesName = source["seriesName"];
	        this.seriesNumber = source["seriesNumber"];
	        this.publisher = source["publisher"];
	        this.date = source["date"];
	        this.isbn = source["isbn"];
	        this.annotation = source["annotation"];
	        this.keywords = source["keywords"];
	    }
	}
	
	export class PreviewPageView {
	    index: number;
	    title: string;
	    html: string;
	
	    static createFrom(source: any = {}) {
	        return new PreviewPageView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.title = source["title"];
	        this.html = source["html"];
	    }
	}
	export class PreviewInfoView {
	    pageCount: number;
	    page: PreviewPageView;
	
	    static createFrom(source: any = {}) {
	        return new PreviewInfoView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pageCount = source["pageCount"];
	        this.page = this.convertValues(source["page"], PreviewPageView);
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
	
	export class PreviewSearchHit {
	    page: number;
	    title: string;
	    context: string;
	
	    static createFrom(source: any = {}) {
	        return new PreviewSearchHit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.title = source["title"];
	        this.context = source["context"];
	    }
	}
	export class PreviewSearchResult {
	    hits: PreviewSearchHit[];
	    total: number;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PreviewSearchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hits = this.convertValues(source["hits"], PreviewSearchHit);
	        this.total = source["total"];
	        this.truncated = source["truncated"];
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

