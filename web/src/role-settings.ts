import type {ConfigOption} from "./AgentConfigMenu";

export type RoleSettings={
  mode:"off"|"api"|"harness";image:string;model:string;effort:string;baseUrl:string;apiModel:string;
  configured:boolean;configOptions:(ConfigOption & {category?:string})[];
};

export function optionField(option:{id:string;category?:string}){
  for(const key of [option.id,option.category]){
    const id=key?.replace(/[-_]/g,"").toLowerCase();
    if(id==="model"||id==="modelid")return "model";
    if(id&&["effort","reasoningeffort","thoughtlevel","thinkinglevel","thinking","reasoning"].includes(id))return "effort";
  }
}

export function endpoint(value:string){
  try{
    const u=new URL(value);
    if(u.username||u.password||u.search||u.hash)return;
    const local=["localhost","[::1]"].includes(u.hostname)||/^127\.\d+\.\d+\.\d+$/.test(u.hostname);
    if(u.protocol==="https:"||local&&u.protocol==="http:")return {local};
  }catch{return}
}

export function payload(s:RoleSettings,key:string,clearKey=false){
  const {mode,image,model,effort,baseUrl,apiModel}=s;
  return {mode,image,model,effort,baseUrl:baseUrl.trim(),apiModel:apiModel.trim(),
    ...(clearKey?{clearKey:true}:mode==="api"&&key.trim()?{apiKey:key.trim()}:{})};
}
