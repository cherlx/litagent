export namespace library {
	
	export class Format {
	    format: string;
	    path: string;
	    size: number;
	    modTime: number;
	    processed: string;
	    processedVer: string;
	    processedDate: string;
	    warnings: string[];
	    err: string;
	
	    static createFrom(source: any = {}) {
	        return new Format(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format = source["format"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.processed = source["processed"];
	        this.processedVer = source["processedVer"];
	        this.processedDate = source["processedDate"];
	        this.warnings = source["warnings"];
	        this.err = source["err"];
	    }
	}
	export class Book {
	    id: string;
	    num: number;
	    path: string;
	    authorDir: string;
	    title: string;
	    authors: string[];
	    series: string;
	    seriesNum: string;
	    lang: string;
	    isbn: string;
	    hasCover: boolean;
	    thumbKey: string;
	    processed: string;
	    processedVer: string;
	    processedDate: string;
	    warnings: string[];
	    err: string;
	    formats: Format[];
	    size: number;
	    modTime: number;
	
	    static createFrom(source: any = {}) {
	        return new Book(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.num = source["num"];
	        this.path = source["path"];
	        this.authorDir = source["authorDir"];
	        this.title = source["title"];
	        this.authors = source["authors"];
	        this.series = source["series"];
	        this.seriesNum = source["seriesNum"];
	        this.lang = source["lang"];
	        this.isbn = source["isbn"];
	        this.hasCover = source["hasCover"];
	        this.thumbKey = source["thumbKey"];
	        this.processed = source["processed"];
	        this.processedVer = source["processedVer"];
	        this.processedDate = source["processedDate"];
	        this.warnings = source["warnings"];
	        this.err = source["err"];
	        this.formats = this.convertValues(source["formats"], Format);
	        this.size = source["size"];
	        this.modTime = source["modTime"];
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
	
	export class Stats {
	    total: number;
	    authors: number;
	    series: number;
	    fb2: number;
	    epub: number;
	    needConvert: number;
	    noCover: number;
	    warned: number;
	    processed: number;
	    readErrors: number;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.authors = source["authors"];
	        this.series = source["series"];
	        this.fb2 = source["fb2"];
	        this.epub = source["epub"];
	        this.needConvert = source["needConvert"];
	        this.noCover = source["noCover"];
	        this.warned = source["warned"];
	        this.processed = source["processed"];
	        this.readErrors = source["readErrors"];
	        this.size = source["size"];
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
	    afterContext: string;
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
	        this.afterContext = source["afterContext"];
	        this.before = source["before"];
	        this.after = source["after"];
	    }
	}
	export class LibraryDeleteDone {
	    deleted: number;
	    errors: string[];

	    static createFrom(source: any = {}) {
	        return new LibraryDeleteDone(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deleted = source["deleted"];
	        this.errors = source["errors"];
	    }
	}
	export class LibraryDeleteFilesDone {
	    deleted: number;
	    booksRemoved: number;
	    errors: string[];

	    static createFrom(source: any = {}) {
	        return new LibraryDeleteFilesDone(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deleted = source["deleted"];
	        this.booksRemoved = source["booksRemoved"];
	        this.errors = source["errors"];
	    }
	}
	export class LibraryStateView {
	    root: string;
	    books: library.Book[];
	    stats: library.Stats;
	    view: string;
	    sort: string;
	
	    static createFrom(source: any = {}) {
	        return new LibraryStateView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.books = this.convertValues(source["books"], library.Book);
	        this.stats = this.convertValues(source["stats"], library.Stats);
	        this.view = source["view"];
	        this.sort = source["sort"];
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
	    profile: string;
	    processed: string;
	    warnings: string[];
	    ruleSetSaved: boolean;
	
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
	        this.profile = source["profile"];
	        this.processed = source["processed"];
	        this.warnings = source["warnings"];
	        this.ruleSetSaved = source["ruleSetSaved"];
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
	export class PreviewTOCEntryView {
	    level: number;
	    title: string;
	    page: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewTOCEntryView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.title = source["title"];
	        this.page = source["page"];
	    }
	}
	export class PreviewInfoView {
	    pageCount: number;
	    toc: PreviewTOCEntryView[];
	    page: PreviewPageView;
	
	    static createFrom(source: any = {}) {
	        return new PreviewInfoView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pageCount = source["pageCount"];
	        this.toc = this.convertValues(source["toc"], PreviewTOCEntryView);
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
	
	

}

