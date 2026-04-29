export namespace app {
	
	export class Status {
	    state: string;
	    error?: string;
	    httpAddr?: string;
	    socksAddr?: string;
	    startedAt?: number;
	    bytesUp?: number;
	    bytesDown?: number;
	    osCertTrusted: boolean;
	    firefoxCertInstalled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.error = source["error"];
	        this.httpAddr = source["httpAddr"];
	        this.socksAddr = source["socksAddr"];
	        this.startedAt = source["startedAt"];
	        this.bytesUp = source["bytesUp"];
	        this.bytesDown = source["bytesDown"];
	        this.osCertTrusted = source["osCertTrusted"];
	        this.firefoxCertInstalled = source["firefoxCertInstalled"];
	    }
	}

}

export namespace certinstall {
	
	export class Result {
	    os: boolean;
	    firefox: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.os = source["os"];
	        this.firefox = source["firefox"];
	        this.message = source["message"];
	    }
	}

}

export namespace config {
	
	export class Config {
	    mode: string;
	    google_ip: string;
	    front_domain: string;
	    script_id: string;
	    script_ids: string[];
	    auth_key: string;
	    listen_host: string;
	    listen_port: number;
	    socks5_enabled: boolean;
	    socks5_port: number;
	    log_level: string;
	    verify_ssl: boolean;
	    lan_sharing: boolean;
	    relay_timeout: number;
	    tls_connect_timeout: number;
	    tcp_connect_timeout: number;
	    max_response_body_bytes: number;
	    chunked_download_extensions: string[];
	    chunked_download_min_size: number;
	    chunked_download_chunk_size: number;
	    chunked_download_max_parallel: number;
	    chunked_download_max_chunks: number;
	    block_hosts: string[];
	    bypass_hosts: string[];
	    direct_google_exclude: string[];
	    youtube_via_relay: boolean;
	    auto_start?: boolean;
	    start_minimized?: boolean;
	    auto_set_sys_proxy?: boolean;
	    launch_at_login?: boolean;
	    ui_language?: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.google_ip = source["google_ip"];
	        this.front_domain = source["front_domain"];
	        this.script_id = source["script_id"];
	        this.script_ids = source["script_ids"];
	        this.auth_key = source["auth_key"];
	        this.listen_host = source["listen_host"];
	        this.listen_port = source["listen_port"];
	        this.socks5_enabled = source["socks5_enabled"];
	        this.socks5_port = source["socks5_port"];
	        this.log_level = source["log_level"];
	        this.verify_ssl = source["verify_ssl"];
	        this.lan_sharing = source["lan_sharing"];
	        this.relay_timeout = source["relay_timeout"];
	        this.tls_connect_timeout = source["tls_connect_timeout"];
	        this.tcp_connect_timeout = source["tcp_connect_timeout"];
	        this.max_response_body_bytes = source["max_response_body_bytes"];
	        this.chunked_download_extensions = source["chunked_download_extensions"];
	        this.chunked_download_min_size = source["chunked_download_min_size"];
	        this.chunked_download_chunk_size = source["chunked_download_chunk_size"];
	        this.chunked_download_max_parallel = source["chunked_download_max_parallel"];
	        this.chunked_download_max_chunks = source["chunked_download_max_chunks"];
	        this.block_hosts = source["block_hosts"];
	        this.bypass_hosts = source["bypass_hosts"];
	        this.direct_google_exclude = source["direct_google_exclude"];
	        this.youtube_via_relay = source["youtube_via_relay"];
	        this.auto_start = source["auto_start"];
	        this.start_minimized = source["start_minimized"];
	        this.auto_set_sys_proxy = source["auto_set_sys_proxy"];
	        this.launch_at_login = source["launch_at_login"];
	        this.ui_language = source["ui_language"];
	    }
	}
	export class MigrationCandidate {
	    Path: string;
	    Source: string;
	
	    static createFrom(source: any = {}) {
	        return new MigrationCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Path = source["Path"];
	        this.Source = source["Source"];
	    }
	}

}

export namespace logging {
	
	export class Entry {
	    // Go type: time
	    time: any;
	    level: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = this.convertValues(source["time"], null);
	        this.level = source["level"];
	        this.message = source["message"];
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

export namespace scanner {
	
	export class Result {
	    ip: string;
	    latency: number;
	    ok: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.latency = source["latency"];
	        this.ok = source["ok"];
	        this.error = source["error"];
	    }
	}

}

