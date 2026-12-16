type Model={id:string;installed:boolean;sizeBytes:number};
export function initialModel(models:Model[],active:string){
  return models.find(m=>m.installed&&m.id===active)?.id
    ?? models.find(m=>m.installed)?.id
    ?? models.reduce<Model|undefined>((best,m)=>!best||m.sizeBytes<best.sizeBytes?m:best,undefined)?.id
    ?? "";
}
