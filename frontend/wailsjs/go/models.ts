export namespace main {
	
	export class Idea {
	    id: string;
	    title: string;
	    notes: string;
	    kind: string;
	    status: string;
	    tags: string[];
	    pinned: boolean;
	    priority: number;
	    link: string;
	    issue: string;
	    // Go type: time
	    created: any;
	    // Go type: time
	    updated: any;
	
	    static createFrom(source: any = {}) {
	        return new Idea(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.notes = source["notes"];
	        this.kind = source["kind"];
	        this.status = source["status"];
	        this.tags = source["tags"];
	        this.pinned = source["pinned"];
	        this.priority = source["priority"];
	        this.link = source["link"];
	        this.issue = source["issue"];
	        this.created = this.convertValues(source["created"], null);
	        this.updated = this.convertValues(source["updated"], null);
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
	export class SettingsInput {
	    dataDir: string;
	    jiraSite: string;
	    jiraEmail: string;
	    jiraProject: string;
	    jiraIssueType: string;
	    jiraToken: string;
	
	    static createFrom(source: any = {}) {
	        return new SettingsInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dataDir = source["dataDir"];
	        this.jiraSite = source["jiraSite"];
	        this.jiraEmail = source["jiraEmail"];
	        this.jiraProject = source["jiraProject"];
	        this.jiraIssueType = source["jiraIssueType"];
	        this.jiraToken = source["jiraToken"];
	    }
	}
	export class SettingsView {
	    dataDir: string;
	    jiraSite: string;
	    jiraEmail: string;
	    jiraProject: string;
	    jiraIssueType: string;
	    hasJiraToken: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SettingsView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dataDir = source["dataDir"];
	        this.jiraSite = source["jiraSite"];
	        this.jiraEmail = source["jiraEmail"];
	        this.jiraProject = source["jiraProject"];
	        this.jiraIssueType = source["jiraIssueType"];
	        this.hasJiraToken = source["hasJiraToken"];
	    }
	}

}

