/*
 * Markata 3MF package reader (MIT, part of markata-go). Reads a ZIP archive in
 * memory with the browser's native DecompressionStream. No filesystem
 * extraction, ZIP64, encryption, or multi-disk support. Every entry name is
 * validated; only entries selected by options.include are inflated, and each
 * is checked against its declared size and CRC-32.
 */
(function (global) {
  'use strict';
  const MiB = 1024 * 1024;
  // Shared with the Go build (pkg/plugins/model_3mf.go): archive, entry count,
  // and central directory limits match, so a poster never outlives the viewer.
  const limits = Object.freeze({ compressed: 128 * MiB, expanded: 256 * MiB, entry: 128 * MiB, entries: 4096, directory: 4 * MiB });
  // Deflate cannot expand more than 1032:1, so a larger declared size is a lie
  // that would otherwise force a large allocation before inflating.
  const maxDeflateRatio = 1032;
  const table = Uint32Array.from({length:256}, (_, value) => {
    for (let bit=0; bit<8; bit++) value=(value>>>1)^((value&1)?0xedb88320:0);
    return value>>>0;
  });
  function crc32(bytes) {
    let crc=0xffffffff;
    for(const byte of bytes) crc=(crc>>>8)^table[(crc^byte)&255];
    return (crc^0xffffffff)>>>0;
  }
  function invalid(message) { throw new Error('Invalid 3MF package: '+message); }
  // options.include(name) selects entries to inflate (default: all). It may
  // throw to reject a package before any entry is inflated.
  async function unpack(buffer, options = {}) {
    const include = typeof options.include === 'function' ? options.include : () => true;
    const bytes = new Uint8Array(buffer);
    if(bytes.length<22 || bytes.length>limits.compressed) invalid('archive size');
    const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
    const u16 = offset => view.getUint16(offset,true);
    const u32 = offset => view.getUint32(offset,true);
    let end=-1;
    for(let i=bytes.length-22;i>=Math.max(0,bytes.length-65557);i--) {
      if(u32(i)===0x06054b50 && i+22+u16(i+20)===bytes.length) { end=i; break; }
    }
    if(end<0) invalid('missing central directory');
    const count=u16(end+10), start=u32(end+16), size=u32(end+12);
    if(u16(end+4)||u16(end+6)||u16(end+8)!==count||count===0||count>limits.entries||
      size>limits.directory||start+size!==end||
      (end>=20&&u32(end-20)===0x07064b50)) invalid('multi-disk, ZIP64, or oversized directory');
    const entries=[], names=new Set(), ranges=[];
    let cursor=start, total=0;
    const decode=new TextDecoder('utf-8',{fatal:true});
    for(let i=0;i<count;i++) {
      if(cursor+46>end || u32(cursor)!==0x02014b50) invalid('central entry');
      const flags=u16(cursor+8), method=u16(cursor+10), crc=u32(cursor+16);
      const compressed=u32(cursor+20), expanded=u32(cursor+24);
      const nameLength=u16(cursor+28), extra=u16(cursor+30), comment=u16(cursor+32);
      const offset=u32(cursor+42), next=cursor+46+nameLength+extra+comment;
      if(!nameLength||next>end||u16(cursor+34)||flags&1||flags&64||
        (method!==0&&method!==8)||expanded>limits.entry||compressed>limits.compressed||
        (method===0&&expanded!==compressed)||
        (method===8&&expanded>compressed*maxDeflateRatio+64)) invalid('entry metadata');
      const name=decode.decode(bytes.subarray(cursor+46,cursor+46+nameLength));
      // ZIP package entries are paths, not filesystem names or JS object keys.
      const parts=name.replace(/\/$/,'').split('/');
      if(name.includes('\\')||name.includes('\0')||name.includes(':')||
        parts.some(p=>!p||p==='.'||p==='..'||p==='__proto__'||p==='constructor'||p==='prototype')||
        names.has(name.toLowerCase())) invalid('unsafe or duplicate entry name');
      names.add(name.toLowerCase());
      if(offset+30>start||u32(offset)!==0x04034b50||u16(offset+6)!==flags||u16(offset+8)!==method)
        invalid('local header');
      const localNameLength=u16(offset+26), localExtra=u16(offset+28);
      const data=offset+30+localNameLength+localExtra;
      if(data+compressed>start||localNameLength!==nameLength||
        decode.decode(bytes.subarray(offset+30,offset+30+localNameLength))!==name) invalid('local entry bounds');
      if(!(flags&8)&&(u32(offset+14)!==crc||u32(offset+18)!==compressed||u32(offset+22)!==expanded))
        invalid('local size or checksum mismatch');
      ranges.push([offset,data+compressed]);
      if(!name.endsWith('/') && include(name)) {
        total+=expanded;
        if(total>limits.expanded) invalid('expanded size budget');
        entries.push({name,method,crc,compressed,expanded,data});
      }
      cursor=next;
    }
    if(cursor!==end) invalid('directory length');
    ranges.sort((a,b)=>a[0]-b[0]);
    for(let i=1;i<ranges.length;i++) if(ranges[i][0]<ranges[i-1][1]) invalid('overlapping entries');
    const result=Object.create(null);
    for(const entry of entries) {
      const input=bytes.subarray(entry.data,entry.data+entry.compressed);
      let output;
      if(entry.method===0) output=input.slice();
      else {
        if(typeof DecompressionStream==='undefined') invalid('browser lacks native decompression');
        const reader=new Blob([input]).stream().pipeThrough(new DecompressionStream('deflate-raw')).getReader();
        output=new Uint8Array(entry.expanded);
        let written=0;
        try {
          while(true) {
            const {value,done}=await reader.read();
            if(done) break;
            if(written+value.length>output.length) { await reader.cancel(); invalid('inflated beyond declared size'); }
            output.set(value,written);
            written+=value.length;
          }
          if(written!==output.length) invalid('inflated size mismatch');
        } finally {reader.releaseLock();}
      }
      if(crc32(output)!==entry.crc) invalid('checksum mismatch');
      result[entry.name]=output;
    }
    if(!result['_rels/.rels']) invalid('missing package relationships');
    return result;
  }
  global.Markata3MFPackage=Object.freeze({unpack, limits});
})(globalThis);
